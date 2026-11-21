package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.api.BookmarkApi;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.vo.UserDetailRes;
import com.fanxb.bookmark.business.user.vo.UserPageRes;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.exception.FormDataException;
import com.fanxb.bookmark.common.service.UserStateService;
import com.fanxb.bookmark.common.util.HashUtil;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

/**
 * 类功能简述：用户管理服务单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class UserManageServiceImplTest {

    private static final String LAST_ADMIN_MESSAGE = "系统至少需要保留一个可登录的管理员";

    @Mock
    private UserDao userDao;

    @Mock
    private UserStateService userStateService;

    @Mock
    private BookmarkApi bookmarkApi;

    private UserManageServiceImpl userManageService;

    @BeforeEach
    void setUp() {
        userManageService = new UserManageServiceImpl(userDao, userStateService, bookmarkApi);
    }

    @Test
    void testUpdateStatusInvalidStatus() {
        assertThrows(FormDataException.class, () -> userManageService.updateStatus(2, 5));

        verify(userDao, never()).selectEnabledAdminIdsForUpdate();
        verify(userDao, never()).updateStatus(anyInt(), anyInt());
    }

    @Test
    void testDisableLastEnabledAdminRejected() {
        mockLockedTarget(buildUser(2, 1, true), List.of(2));

        CustomException e = assertThrows(CustomException.class, () -> userManageService.updateStatus(2, 0));

        assertEquals(LAST_ADMIN_MESSAGE, e.getMessage());
        verify(userDao, never()).updateStatus(anyInt(), anyInt());
        verify(userStateService, never()).disable(anyInt());
    }

    @Test
    void testDisableAdminWhenAnotherEnabledAdminExists() {
        mockLockedTarget(buildUser(2, 1, true), List.of(1, 2));

        userManageService.updateStatus(2, 0);

        verify(userDao).updateStatus(2, 0);
        verify(userStateService).disable(2);
    }

    @Test
    void testDisableNormalUserWhenOnlyOneAdminExists() {
        mockLockedTarget(buildUser(2, 1, false), List.of(1));

        userManageService.updateStatus(2, 0);

        verify(userDao).updateStatus(2, 0);
        verify(userStateService).disable(2);
    }

    @Test
    void testEnableUser() {
        mockLockedTarget(buildUser(2, 0, false), List.of(1));

        userManageService.updateStatus(2, 1);

        verify(userDao).updateStatus(2, 1);
        verify(userStateService).enable(2);
        verify(userStateService, never()).disable(anyInt());
    }

    @Test
    void testUpdateStatusTargetNotExist() {
        when(userDao.selectEnabledAdminIdsForUpdate()).thenReturn(List.of(1));
        when(userDao.selectByUserIdForUpdate(9)).thenReturn(null);

        FormDataException e = assertThrows(FormDataException.class, () -> userManageService.updateStatus(9, 0));

        assertEquals("用户不存在", e.getMessage());
        verify(userDao, never()).updateStatus(anyInt(), anyInt());
    }

    @Test
    void testRevokeLastEnabledAdminRejected() {
        mockLockedTarget(buildUser(2, 1, true), List.of(2));

        CustomException e = assertThrows(CustomException.class, () -> userManageService.updateAdmin(2, false));

        assertEquals(LAST_ADMIN_MESSAGE, e.getMessage());
        verify(userDao, never()).updateAdmin(anyInt(), org.mockito.ArgumentMatchers.anyBoolean());
    }

    @Test
    void testGrantAdminToNormalUser() {
        mockLockedTarget(buildUser(2, 1, false), List.of(1));

        userManageService.updateAdmin(2, true);

        verify(userDao).updateAdmin(2, true);
    }

    @Test
    void testRevokeAdminWhenAnotherEnabledAdminExists() {
        mockLockedTarget(buildUser(2, 1, true), List.of(1, 2));

        userManageService.updateAdmin(2, false);

        verify(userDao).updateAdmin(2, false);
    }

    @Test
    void testAdminUpdateUsesStableLockOrder() {
        mockLockedTarget(buildUser(2, 1, false), List.of(1));

        userManageService.updateAdmin(2, true);

        InOrder order = inOrder(userDao);
        order.verify(userDao).selectEnabledAdminIdsForUpdate();
        order.verify(userDao).selectByUserIdForUpdate(2);
        order.verify(userDao).updateAdmin(2, true);
    }

    @Test
    void testStatusUpdateUsesStableLockOrder() {
        mockLockedTarget(buildUser(2, 1, false), List.of(1));

        userManageService.updateStatus(2, 0);

        InOrder order = inOrder(userDao);
        order.verify(userDao).selectEnabledAdminIdsForUpdate();
        order.verify(userDao).selectByUserIdForUpdate(2);
        order.verify(userDao).updateStatus(2, 0);
    }

    @Test
    void testResetPasswordWorksForAdminWithoutSpecialCase() {
        User user = buildUser(2, 1, true);
        when(userDao.selectByUserIdOrGithubId(2, null)).thenReturn(user);

        userManageService.resetPassword(2, "newPass");

        verify(userDao).updatePasswordByUserId(2, HashUtil.getPassword("newPass"));
        verify(userStateService).markPasswordReset(2);
    }

    @Test
    void testResetPasswordUserNotExist() {
        when(userDao.selectByUserIdOrGithubId(9, null)).thenReturn(null);

        FormDataException e = assertThrows(FormDataException.class, () -> userManageService.resetPassword(9, "newPass"));

        assertEquals("用户不存在", e.getMessage());
        verify(userDao, never()).updatePasswordByUserId(anyInt(), org.mockito.ArgumentMatchers.anyString());
    }

    @Test
    void testDetailReturnsAdminIdentity() {
        when(userDao.selectByUserIdOrGithubId(2, null)).thenReturn(buildUser(2, 1, true));
        when(bookmarkApi.countBookmarkByUserId(2)).thenReturn(12L);

        UserDetailRes res = userManageService.detail(2);

        assertEquals(2, res.getUserId());
        assertEquals("user2", res.getUsername());
        assertTrue(res.getIsAdmin());
        assertEquals(12L, res.getBookmarkCount());
    }

    @Test
    void testPageClampAndAdminIdentity() {
        when(userDao.selectUserPage("abc", 0, 100)).thenReturn(List.of(buildUser(2, 1, false)));
        when(userDao.countUser("abc")).thenReturn(1L);

        UserPageRes res = userManageService.page(0, 1000, "abc");

        assertEquals(1L, res.getTotal());
        assertEquals(1, res.getList().size());
        assertFalse(res.getList().get(0).getIsAdmin());
    }

    @Test
    void testPageBlankKeyword() {
        when(userDao.selectUserPage(null, 0, 10)).thenReturn(List.of());
        when(userDao.countUser(null)).thenReturn(0L);

        UserPageRes res = userManageService.page(1, 10, "  ");

        assertEquals(0L, res.getTotal());
        assertEquals(0, res.getList().size());
    }

    private void mockLockedTarget(User user, List<Integer> enabledAdminIds) {
        when(userDao.selectEnabledAdminIdsForUpdate()).thenReturn(enabledAdminIds);
        when(userDao.selectByUserIdForUpdate(user.getUserId())).thenReturn(user);
    }

    private User buildUser(int userId, int status, boolean isAdmin) {
        User user = new User();
        user.setUserId(userId);
        user.setUsername("user" + userId);
        user.setEmail("user" + userId + "@test.com");
        user.setIcon("");
        user.setCreateTime(1L);
        user.setLastLoginTime(2L);
        user.setStatus(status);
        user.setIsAdmin(isAdmin);
        return user;
    }
}
