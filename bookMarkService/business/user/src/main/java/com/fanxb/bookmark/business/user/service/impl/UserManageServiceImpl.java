package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.api.BookmarkApi;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.service.UserManageService;
import com.fanxb.bookmark.business.user.service.UserService;
import com.fanxb.bookmark.business.user.vo.UserCreateBody;
import com.fanxb.bookmark.business.user.vo.UserDetailRes;
import com.fanxb.bookmark.business.user.vo.UserItemRes;
import com.fanxb.bookmark.business.user.vo.UserPageRes;
import com.fanxb.bookmark.business.user.vo.UserUpdateBody;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.exception.FormDataException;
import com.fanxb.bookmark.common.service.UserStateService;
import com.fanxb.bookmark.common.util.HashUtil;
import com.fanxb.bookmark.common.util.StringUtil;
import lombok.RequiredArgsConstructor;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/**
 * 类功能简述：用户管理服务实现
 * 类功能详述：身份与启禁用更新统一先锁定启用管理员，再锁定目标用户；禁用与重置密码写用户状态标记吊销旧 JWT
 *
 * @author fanxb
 */
@Service
@RequiredArgsConstructor
public class UserManageServiceImpl implements UserManageService {

    private static final int ENABLE_STATUS = 1;

    private static final int DISABLE_STATUS = 0;

    private static final int MAX_PAGE_SIZE = 100;

    private static final String LAST_ADMIN_MESSAGE = "系统至少需要保留一个可登录的管理员";

    private final UserDao userDao;

    private final UserStateService userStateService;

    private final BookmarkApi bookmarkApi;

    private final SearchEngineService searchEngineService;

    @Override
    public UserPageRes page(int pageNum, int pageSize, String keyword) {
        int safePageNum = Math.max(pageNum, 1);
        int safePageSize = Math.min(Math.max(pageSize, 1), MAX_PAGE_SIZE);
        String trimmedKeyword = StringUtil.isEmpty(keyword) ? null : keyword.trim();
        List<User> users = userDao.selectUserPage(trimmedKeyword, (safePageNum - 1) * safePageSize, safePageSize);
        List<UserItemRes> list = new ArrayList<>();
        if (users != null) {
            for (User user : users) {
                list.add(toItemRes(user));
            }
        }
        return new UserPageRes(userDao.countUser(trimmedKeyword), list);
    }

    @Override
    public UserDetailRes detail(int userId) {
        User user = getUser(userId);
        UserDetailRes res = new UserDetailRes();
        res.setUserId(user.getUserId());
        res.setUsername(user.getUsername());
        res.setEmail(user.getEmail());
        res.setIcon(user.getIcon());
        res.setCreateTime(user.getCreateTime());
        res.setLastLoginTime(user.getLastLoginTime());
        res.setStatus(user.getStatus());
        res.setIsAdmin(Boolean.TRUE.equals(user.getIsAdmin()));
        res.setBookmarkCount(bookmarkApi.countBookmarkByUserId(userId));
        return res;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void create(UserCreateBody body) {
        User user = new User();
        user.setUsername(body.getUsername());
        user.setEmail(body.getEmail());
        user.setIcon(UserService.DEFAULT_ICON);
        user.setPassword(HashUtil.getPassword(body.getPassword()));
        long now = System.currentTimeMillis();
        user.setCreateTime(now);
        user.setLastLoginTime(now);
        user.setVersion(0);
        user.setIsAdmin(false);
        try {
            userDao.addOne(user);
        } catch (DuplicateKeyException e) {
            throw toDuplicateException(e);
        }
        searchEngineService.newUserInit(user.getUserId());
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void updateProfile(UserUpdateBody body) {
        User target = userDao.selectByUserIdForUpdate(body.getUserId());
        if (target == null) {
            throw new FormDataException("用户不存在");
        }
        try {
            userDao.updateProfile(body.getUserId(), body.getUsername(), body.getEmail());
        } catch (DuplicateKeyException e) {
            throw toDuplicateException(e);
        }
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void updateStatus(int userId, int status) {
        if (status != ENABLE_STATUS && status != DISABLE_STATUS) {
            throw new FormDataException("用户状态非法");
        }
        AdminProtectedUser protectedUser = lockAdminProtectedUser(userId);
        if (status == DISABLE_STATUS && isEnabledAdmin(protectedUser.user()) && protectedUser.enabledAdminIds().size() <= 1) {
            throw new CustomException(LAST_ADMIN_MESSAGE);
        }
        userDao.updateStatus(userId, status);
        if (status == DISABLE_STATUS) {
            userStateService.disable(userId);
        } else {
            userStateService.enable(userId);
        }
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void updateAdmin(int userId, boolean isAdmin) {
        AdminProtectedUser protectedUser = lockAdminProtectedUser(userId);
        if (!isAdmin && isEnabledAdmin(protectedUser.user()) && protectedUser.enabledAdminIds().size() <= 1) {
            throw new CustomException(LAST_ADMIN_MESSAGE);
        }
        userDao.updateAdmin(userId, isAdmin);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void resetPassword(int userId, String password) {
        getUser(userId);
        userDao.updatePasswordByUserId(userId, HashUtil.getPassword(password));
        userStateService.markPasswordReset(userId);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void delete(int userId) {
        AdminProtectedUser protectedUser = lockAdminProtectedUser(userId);
        if (isEnabledAdmin(protectedUser.user()) && protectedUser.enabledAdminIds().size() <= 1) {
            throw new CustomException(LAST_ADMIN_MESSAGE);
        }
        userDao.deleteByUserId(userId);
    }

    /**
     * 统一敏感更新入口：按固定顺序锁定全部启用管理员和目标用户
     */
    private AdminProtectedUser lockAdminProtectedUser(int userId) {
        List<Integer> enabledAdminIds = userDao.selectEnabledAdminIdsForUpdate();
        User target = userDao.selectByUserIdForUpdate(userId);
        if (target == null) {
            throw new FormDataException("用户不存在");
        }
        return new AdminProtectedUser(target, enabledAdminIds);
    }

    private boolean isEnabledAdmin(User user) {
        return Boolean.TRUE.equals(user.getIsAdmin()) && Integer.valueOf(ENABLE_STATUS).equals(user.getStatus());
    }

    private User getUser(int userId) {
        User user = userDao.selectByUserIdOrGithubId(userId, null);
        if (user == null) {
            throw new FormDataException("用户不存在");
        }
        return user;
    }

    private FormDataException toDuplicateException(DuplicateKeyException e) {
        String message = e.getMostSpecificCause().getMessage();
        String detail = message == null ? "" : message.toLowerCase(Locale.ROOT);
        if (detail.contains("usernameindex")) {
            return new FormDataException("用户名已存在");
        }
        if (detail.contains("emailindex")) {
            return new FormDataException("邮箱已存在");
        }
        return new FormDataException("用户名或邮箱已存在");
    }

    private UserItemRes toItemRes(User user) {
        UserItemRes res = new UserItemRes();
        res.setUserId(user.getUserId());
        res.setUsername(user.getUsername());
        res.setEmail(user.getEmail());
        res.setIcon(user.getIcon());
        res.setCreateTime(user.getCreateTime());
        res.setLastLoginTime(user.getLastLoginTime());
        res.setStatus(user.getStatus());
        res.setIsAdmin(Boolean.TRUE.equals(user.getIsAdmin()));
        return res;
    }

    private record AdminProtectedUser(User user, List<Integer> enabledAdminIds) {
    }
}
