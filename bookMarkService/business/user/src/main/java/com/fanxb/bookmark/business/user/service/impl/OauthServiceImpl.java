package com.fanxb.bookmark.business.user.service.impl;

import cn.hutool.core.util.StrUtil;

import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.service.OauthService;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.service.UserService;
import com.fanxb.bookmark.business.user.vo.OauthBody;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.exception.FormDataException;
import com.fanxb.bookmark.common.util.HttpUtil;
import com.fanxb.bookmark.common.util.JwtUtil;
import com.fasterxml.jackson.databind.node.ObjectNode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.Collections;
import java.util.HashMap;
import java.util.Map;

import static com.fanxb.bookmark.business.user.service.UserService.LONG_EXPIRE_TIME;
import static com.fanxb.bookmark.business.user.service.UserService.SHORT_EXPIRE_TIME;

/**
 * OAuth交互类
 *
 * @author fanxb
 * @date 2021/3/10
 **/
@Service
@Slf4j
public class OauthServiceImpl implements OauthService {

    @Value("${OAuth.github.clientId}")
    private String githubClientId;
    @Value("${OAuth.github.secret}")
    private String githubSecret;
    @Autowired
    private SearchEngineService searchEngineService;
    private final UserDao userDao;
    private final UserService userService;

    @Autowired
    public OauthServiceImpl(UserDao userDao, UserService userService) {
        this.userDao = userDao;
        this.userService = userService;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public String oAuthCheck(OauthBody body) {
        User current, other = new User();
        if (StrUtil.equals(body.getType(), OauthBody.GITHUB)) {
            Map<String, String> header = new HashMap<>(2);
            header.put("accept", "application/json");
            String url = "https://github.com/login/oauth/access_token?client_id=" + githubClientId + "&client_secret=" + githubSecret + "&code=" + body.getCode();
            ObjectNode obj;
            try {
                obj = HttpUtil.getObj(url, header, true);
            } catch (RuntimeException e) {
                // HttpUtil 的异常包含完整请求地址，禁止将 OAuth 密钥和授权码写入日志。
                throw new CustomException("GitHub 授权请求失败，请稍后重试");
            }
            String accessToken = obj.path("access_token").asText(null);
            if (StrUtil.isEmpty(accessToken)) {
                throw new CustomException("github登陆失败，请稍后重试");
            }
            header.put("Authorization", "token " + accessToken);
            ObjectNode userInfo = HttpUtil.getObj("https://api.github.com/user", header, true);
            other.setGithubId(userInfo.path("id").asLong());
            if (other.getGithubId() <= 0) {
                throw new CustomException("登录异常，请稍后重试");
            }
            current = userDao.selectByUserIdOrGithubId(null, other.getGithubId());
            if (current == null) {
                String email = userInfo.path("email").asText(null);
                if (StrUtil.isBlank(email) || email.length() > 40) {
                    throw new FormDataException("首次 GitHub 登录需要公开邮箱，长度不超过40位");
                }
                other.setEmail(email);
                other.setUsername(userInfo.path("login").asText());
                current = userDao.selectByUsernameOrEmail(null, email);
                if (current != null && current.getGithubId() != null && current.getGithubId() > 0) {
                    throw new FormDataException("该邮箱已绑定其他 GitHub 账号");
                }
            }
        } else {
            throw new CustomException("不支持的登陆方式" + body.getType());
        }
        User newest = dealOauth(current, other);
        if (newest.getStatus() != null && newest.getStatus() == 0) {
            throw new FormDataException("账号已被禁用，请联系管理员");
        }
        return JwtUtil.encode(Collections.singletonMap("userId", String.valueOf(newest.getUserId())), CommonConstant.jwtSecret
                , body.isRememberMe() ? LONG_EXPIRE_TIME : SHORT_EXPIRE_TIME);
    }

    /**
     * oauth登陆
     *
     * @param current 当前是否存在该用户
     * @param other   第三方获取的数据
     * @return User 最新的用户信息
     * @author fanxb
     * @date 2021/3/11
     **/
    private User dealOauth(User current, User other) {
        if (current == null) {
            //判断用户名是否可用
            if (StrUtil.isBlank(other.getUsername()) || other.getUsername().length() > 20 || userDao.usernameExist(other.getUsername())) {
                other.setUsername(userService.createNewUsername());
            }
            other.setPassword("");
            other.setCreateTime(System.currentTimeMillis());
            other.setLastLoginTime(System.currentTimeMillis());
            other.setIcon(UserService.DEFAULT_ICON);
            other.setCreateTime(System.currentTimeMillis());
            other.setLastLoginTime(System.currentTimeMillis());
            other.setVersion(0);
            other.setIsAdmin(false);
            userDao.addOne(other);
            searchEngineService.newUserInit(other.getUserId());
            return other;
        } else {
            if (!other.getGithubId().equals(current.getGithubId())) {
                current.setGithubId(other.getGithubId());
                userDao.updateEmailAndGithubId(current);
            }
            return current;
        }
    }
}
