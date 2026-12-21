package com.fanxb.bookmark.business.user.service.impl;

import cn.hutool.core.util.RandomUtil;
import cn.hutool.core.util.StrUtil;
import com.fanxb.bookmark.business.api.BookmarkApi;
import com.fanxb.bookmark.business.user.constant.FileConstant;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.service.UserService;
import com.fanxb.bookmark.business.user.vo.LoginBody;
import com.fanxb.bookmark.business.user.vo.RegisterBody;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.constant.NumberConstant;
import com.fanxb.bookmark.common.constant.RedisConstant;
import com.fanxb.bookmark.common.entity.MailInfo;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.service.UserStateService;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.dao.DuplicateKeyException;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.exception.FormDataException;
import com.fanxb.bookmark.common.util.*;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.multipart.MultipartFile;

import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.*;
import java.util.concurrent.TimeUnit;

/**
 * 类功能简述：
 * 类功能详述：
 *
 * @author fanxb
 * @date 2019/7/5 17:39
 */
@Service
@Slf4j
public class UserServiceImpl implements UserService {
    /**
     * 登陆最大重试次数
     */
    private static final int LOGIN_COUNT = 5;
    /**
     * 用户禁用状态
     */
    private static final int DISABLE_STATUS = 0;
    @Autowired
    private SearchEngineService searchEngineService;

    @Value("${INITIAL_ADMIN_PASSWORD:#{null}}")
    private String initialAdminPassword;

    private final UserDao userDao;
    private final StringRedisTemplate redisTemplate;
    private final BookmarkApi bookmarkApi;
    private final UserStateService userStateService;
    private static final DefaultRedisScript<Long> CONSUME_CODE = new DefaultRedisScript<>(
            "if redis.call('get', KEYS[1]) == ARGV[1] then return redis.call('del', KEYS[1]) else return 0 end", Long.class);

    @Autowired
    public UserServiceImpl(UserDao userDao, StringRedisTemplate redisTemplate, BookmarkApi bookmarkApi, UserStateService userStateService) {
        this.userDao = userDao;
        this.redisTemplate = redisTemplate;
        this.bookmarkApi = bookmarkApi;
        this.userStateService = userStateService;
    }

    /**
     * Description: 向目标发送验证码
     *
     * @param email 目标
     * @author fanxb
     * @date 2019/7/5 17:48
     */
    public void sendAuthCode(String email) {
        MailInfo info = new MailInfo();
        info.setSubject("签签世界重置密码验证码");
        String code = StringUtil.getRandomString(6, 2);
        info.setContent(code + " 是您的验证码，注意验证码有效期为15分钟哦！");
        info.setReceiver(email);
        if (CommonConstant.isDev) {
            code = "123456";
        } else {
            MailUtil.sendTextMail(info);
        }
        RedisUtil.set(CommonConstant.authCodeKey(email), code, CommonConstant.AUTH_CODE_EXPIRE);
    }

    /**
     * Description: 用户注册
     *
     * @param body 注册表单
     * @author fanxb
     * @date 2019/7/6 11:30
     */
    @Transactional(rollbackFor = Exception.class)
    public String register(RegisterBody body) {
        User user = userDao.selectByUsernameOrEmail(body.getUsername(), body.getEmail());
        if (user != null) {
            throw new FormDataException(user.getUsername().equalsIgnoreCase(body.getUsername()) ? "用户名已经被注册" : "邮箱已经被注册");
        }
        user = new User();
        user.setUsername(body.getUsername());
        user.setEmail(body.getEmail());
        user.setIcon(DEFAULT_ICON);
        user.setPassword(HashUtil.sha1(HashUtil.md5(body.getPassword())));
        user.setCreateTime(System.currentTimeMillis());
        user.setLastLoginTime(System.currentTimeMillis());
        user.setVersion(0);
        user.setIsAdmin(false);
        try {
            userDao.addOne(user);
        } catch (DuplicateKeyException e) {
            throw new FormDataException("用户名或邮箱已经被注册");
        }
        searchEngineService.newUserInit(user.getUserId());
        Map<String, String> data = new HashMap<>(1);
        data.put("userId", String.valueOf(user.getUserId()));
        return JwtUtil.encode(data, CommonConstant.jwtSecret, LONG_EXPIRE_TIME);
    }

    /**
     * 用户表为空时创建初始化管理员并初始化默认数据
     *
     * @return 仅旧部署自动生成随机密码时返回明文
     * @author fanxb
     */
    @Override
    @Transactional(rollbackFor = Exception.class)
    public String initializeAdmin() {
        if (userDao.countUser(null) > 0) {
            return null;
        }
        // 旧部署未传此变量时沿用随机密码；集成镜像显式传入，空库必须设置。
        boolean dev = CommonConstant.isDev;
        String password = dev ? "123456" : initialAdminPassword;
        if (password == null) {
            password = RandomUtil.randomString(8);
        } else if (!password.matches("[a-zA-Z0-9_]{6,18}")) {
            throw new IllegalStateException("首次启动请设置 INITIAL_ADMIN_PASSWORD（6 到 18 位字母、数字或下划线）");
        }
        User user = new User();
        user.setUsername("admin");
        user.setEmail("admin@example.com");
        user.setIcon(DEFAULT_ICON);
        user.setPassword(HashUtil.getPassword(password));
        user.setCreateTime(System.currentTimeMillis());
        user.setLastLoginTime(System.currentTimeMillis());
        user.setVersion(0);
        user.setIsAdmin(true);
        userDao.addOne(user);
        searchEngineService.newUserInit(user.getUserId());
        return dev || initialAdminPassword != null ? null : password;
    }

    /**
     * Description: 登录
     *
     * @param body 登录表单
     * @return string
     * @author fanxb
     * @date 2019/7/6 16:37
     */
    public String login(LoginBody body) {
        String key = RedisConstant.getUserFailCountKey(body.getStr());
        String count = redisTemplate.opsForValue().get(key);
        if (count != null && Integer.parseInt(count) >= LOGIN_COUNT) {
            redisTemplate.expire(key, 30, TimeUnit.MINUTES);
            throw new FormDataException("您已连续输错密码5次，请30分钟后再试，或联系管理员处理");
        }
        User userInfo = userDao.selectByUsernameOrEmail(body.getStr(), body.getStr());
        if (userInfo == null || StrUtil.isEmpty(userInfo.getPassword()) || !HashUtil.sha1(HashUtil.md5(body.getPassword())).equals(userInfo.getPassword())) {
            redisTemplate.opsForValue().set(key, count == null ? "1" : String.valueOf(Integer.parseInt(count) + 1), 30, TimeUnit.MINUTES);
            throw new FormDataException("账号密码错误");
        }
        if (userInfo.getStatus() != null && userInfo.getStatus() == DISABLE_STATUS) {
            throw new FormDataException("账号已被禁用，请联系管理员");
        }
        redisTemplate.delete(key);
        userDao.updateLastLoginTime(System.currentTimeMillis(), userInfo.getUserId());
        return JwtUtil.encode(Collections.singletonMap("userId", String.valueOf(userInfo.getUserId())), CommonConstant.jwtSecret
                , body.isRememberMe() ? LONG_EXPIRE_TIME : SHORT_EXPIRE_TIME);
    }

    /**
     * Description: 重置密码
     *
     * @param body 重置密码 由于参数和注册差不多，所以用同一个表单
     * @author fanxb
     * @date 2019/7/9 19:59
     */
    @Transactional(rollbackFor = Exception.class)
    public void resetPassword(RegisterBody body) {
        if (body.getPassword() == null || !body.getPassword().matches("\\w{6,18}")) {
            throw new FormDataException("密码为6-18位数字、字母或下划线");
        }
        User user = userDao.selectByUsernameOrEmail(null, body.getEmail());
        if (user == null) {
            throw new FormDataException("用户不存在");
        }
        String codeKey = CommonConstant.authCodeKey(body.getEmail());
        if (StringUtil.isEmpty(body.getAuthCode()) || !Long.valueOf(1).equals(
                redisTemplate.execute(CONSUME_CODE, List.of(codeKey), body.getAuthCode()))) {
            throw new FormDataException("验证码错误");
        }
        userDao.resetPassword(HashUtil.getPassword(body.getPassword()), body.getEmail());
        userStateService.markPasswordReset(user.getUserId());
        redisTemplate.delete(List.of(RedisConstant.getUserFailCountKey(user.getUsername()), RedisConstant.getUserFailCountKey(user.getEmail())));
    }

    public void logout() {
        UserContext context = UserContextHolder.get();
        userStateService.revokeSession(context.getSessionId(), context.getJwtExpiresAt());
    }

    // 插件与网页独立退出，插件登录不延长已有会话的有效期。
    public String pluginSession() {
        UserContext context = UserContextHolder.get();
        long ttl = context.getJwtExpiresAt().getTime() - System.currentTimeMillis();
        return JwtUtil.encode(Map.of("userId", String.valueOf(context.getUserId())), CommonConstant.jwtSecret, ttl);
    }

    /**
     * Description: 根据userId获取用户信息
     *
     * @param userId userId
     * @return com.fanxb.bookmark.common.entity.po.User
     * @author fanxb
     * @date 2019/7/30 15:57
     */
    public User getUserInfo(int userId) {
        User user = userDao.selectByUserIdOrGithubId(userId, null);
        user.setNoPassword(StrUtil.isEmpty(user.getPassword()));
        return user;
    }

    /**
     * 修改用户头像
     *
     * @param file file
     * @return 访问路径
     */
    @Transactional(rollbackFor = Exception.class)
    public String updateIcon(MultipartFile file) throws Exception {
        if (file.getSize() > ICON_SIZE * NumberConstant.K_SIZE) {
            throw new FormDataException("文件大小超过限制");
        }
        int userId = UserContextHolder.get().getUserId();
        String fileName = file.getOriginalFilename();
        if (file.isEmpty() || fileName == null || !fileName.matches("(?i).+\\.(png|jpe?g|gif|webp|bmp|ico|avif)")) {
            throw new FormDataException("请选择有效的头像图片");
        }
        String path = FileConstant.ICON_PATH + "/" + userId + "." + System.currentTimeMillis() + fileName.substring(fileName.lastIndexOf("."));
        Path realPath = Paths.get(CommonConstant.fileSavePath, path);
        FileUtil.ensurePathExist(realPath.getParent().toString());
        file.transferTo(realPath);
        path = "/" + path;
        userDao.updateUserIcon(userId, path);
        return path;
    }

    /**
     * 功能描述: 密码校验，校验成功返回一个actionId，以执行敏感操作
     *
     * @param password password
     * @return java.lang.String
     * @author fanxb
     * @date 2019/11/11 23:41
     */
    public String checkPassword(String password) {
        int userId = UserContextHolder.get().getUserId();
        String pass = HashUtil.getPassword(password);
        User user = userDao.selectByUserIdOrGithubId(userId, null);
        if (!user.getPassword().equals(pass)) {
            throw new FormDataException("密码错误,请重试");
        }
        String actionId = UUID.randomUUID().toString().replaceAll("-", "");
        String key = RedisConstant.getPasswordCheckKey(userId, actionId);
        RedisUtil.set(key, "1", 5 * 60 * 1000);
        return actionId;
    }

    @Override
    public String createNewUsername() {
        while (true) {
            String name = RandomUtil.randomString(8);
            if (!userDao.usernameExist(name)) {
                return name;
            }
        }
    }

    @Override
    public int getCurrentUserVersion(int userId) {
        return userDao.getUserVersion(userId);
    }

    @Override
    public void updateAllUserIcon() {
        ThreadPoolUtil.execute(() -> {
            log.info("开始更新所有人icon");
            int start = 0, size = 1000;
            List<Integer> ids;
            while ((ids = userDao.selectUserIdPage(start, size)).size() > 0) {
                start += size;
                ids.forEach(bookmarkApi::updateUserBookmarkIcon);
            }
            log.info("结束更新所有人icon");
        });
    }

    @Override
    public Map<Integer, Set<String>> dealAllUserBookmark(boolean delete) {
        log.info("开始处理所有问题书签数据");
        int start = 0, size = 1000;
        List<Integer> ids;
        Map<Integer, Set<String>> res = new HashMap<>(1000);
        while ((ids = userDao.selectUserIdPage(start, size)).size() > 0) {
            start += size;
            ids.forEach(id -> {
                Set<String> oneUser = bookmarkApi.dealBadBookmark(delete, id);
                if (oneUser.size() > 0) {
                    res.put(id, oneUser);
                }
            });
        }
        log.info("处理完毕");
        return res;
    }
}
