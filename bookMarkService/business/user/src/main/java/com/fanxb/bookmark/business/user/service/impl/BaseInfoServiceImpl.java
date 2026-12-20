package com.fanxb.bookmark.business.user.service.impl;

import cn.hutool.core.util.StrUtil;
import com.fanxb.bookmark.business.user.constant.RedisConstant;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.entity.SearchEngine;
import com.fanxb.bookmark.business.user.service.BaseInfoService;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.vo.EmailUpdateBody;
import com.fanxb.bookmark.business.user.vo.UpdatePasswordBody;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.entity.MailInfo;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.*;
import lombok.RequiredArgsConstructor;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.UUID;

/**
 * 类功能简述：
 * 类功能详述：
 *
 * @author fanxb
 * @date 2019/9/18 15:54
 */
@Service
@RequiredArgsConstructor
public class BaseInfoServiceImpl implements BaseInfoService {

    private static final String VERIFY_EMAIL = FileUtil.streamToString(BaseInfoServiceImpl.class
            .getClassLoader().getResourceAsStream("verifyEmail.html"));

    private static final String VERIFY_EMAIL_PATH = "/public/verifyEmail?key=";

    private final UserDao userDao;
    private final SearchEngineService searchEngineService;

    private record EmailChange(int userId, String currentEmail, String newEmail) {
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void changePassword(UpdatePasswordBody body) {
        int userId = UserContextHolder.get().getUserId();
        String password = userDao.selectByUserIdForUpdate(userId).getPassword();
        if (StrUtil.isNotEmpty(password) && !StrUtil.equals(password, HashUtil.getPassword(body.getOldPassword()))) {
            throw new CustomException("旧密码错误");
        }
        userDao.updatePasswordByUserId(userId, HashUtil.getPassword(body.getPassword()));
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void updateUsername(String username) {
        try {
            userDao.updateUsernameByUserId(UserContextHolder.get().getUserId(), username);
        } catch (DuplicateKeyException e) {
            throw new CustomException("用户名已经被注册");
        }
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void updateEmail(EmailUpdateBody body) {
        int userId = UserContextHolder.get().getUserId();
        User user = userDao.selectByUserIdOrGithubId(userId, null);
        if (StrUtil.isBlank(user.getPassword()) || !StrUtil.equals(user.getPassword(), HashUtil.getPassword(body.getOldPassword()))) {
            throw new CustomException("密码校验失败，无法更新email");
        }
        if (userDao.selectByUsernameOrEmail(null, body.getEmail()) != null) {
            throw new CustomException("邮箱已经被注册");
        }
        String secret = UUID.randomUUID().toString().replace("-", "");
        String url = VERIFY_EMAIL.replace("XXXX", StrUtil.removeSuffix(CommonConstant.serviceAddress, "/") + VERIFY_EMAIL_PATH + secret);
        MailUtil.sendMail(new MailInfo(body.getEmail(), "验证邮箱", url), true);
        EmailChange change = new EmailChange(userId, user.getEmail(), body.getEmail());
        RedisUtil.set(RedisConstant.getUpdateEmailKey(secret), JsonUtil.obj2String(change), TimeUtil.DAY_MS);
        userDao.updateNewEmailByUserId(userId, body.getEmail());
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void verifyEmail(String secret) {
        String key = RedisConstant.getUpdateEmailKey(secret);
        EmailChange change = RedisUtil.get(key, EmailChange.class);
        try {
            if (change == null || userDao.updateEmailByUserId(change.userId(), change.currentEmail(), change.newEmail()) != 1) {
                throw new CustomException("验证链接已失效，请重新申请");
            }
        } catch (DuplicateKeyException e) {
            throw new CustomException("邮箱已经被注册");
        }
        RedisUtil.delete(key);
    }

    @Override
    public void changeDefaultSearchEngine(String name) {
        // 兼容旧入口，只切换当前用户的搜索引擎，不能用请求体更新整条用户记录。
        SearchEngine engine = searchEngineService.list().stream()
                .filter(item -> ("icon-" + name).equals(item.getIcon()))
                .findFirst().orElseThrow(() -> new CustomException("搜索引擎不存在"));
        searchEngineService.setChecked(engine.getId());
    }
}
