package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.api.BookmarkApi;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.service.UserService;
import com.fanxb.bookmark.business.user.vo.UserCreateBody;
import com.fanxb.bookmark.business.user.vo.UserDetailRes;
import com.fanxb.bookmark.business.user.vo.UserPageRes;
import com.fanxb.bookmark.business.user.vo.UserUpdateBody;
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
import org.springframework.dao.DuplicateKeyException;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoMoreInteractions;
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

    @Mock
    private SearchEngineService searchEngineService;

    private UserManageServiceImpl userManageService;

    @BeforeEach
    void setUp() {
        userManageService = new UserManageServiceImpl(userDao, userStateService, bookmarkApi, searchEngineService);
    }

    @Test
    void testCreateInitializesNormalUserAndSearchEngine() {
        UserCreateBody body = buildCreateBody("new_user", "new@test.com", "secret1");
        doAnswer(invocation -> {
            invocation.getArgument(0, User.class).setUserId(7);
            return null;
        }).when(userDao).addOne(org.mockito.ArgumentMatchers.any(User.class));

        long before = System.currentTimeMillis();
        userManageService.create(body);
        long after = System.currentTimeMillis();

        org.mockito.ArgumentCaptor<User> captor = org.mockito.ArgumentCaptor.forClass(User.class);
        verify(userDao).addOne(captor.capture());
        User created = captor.getValue();
        assertEquals("new_user", created.getUsername());
        assertEquals("new@test.com", created.getEmail());
        assertEquals(UserService.DEFAULT_ICON, created.getIcon());
        assertEquals(HashUtil.getPassword("secret1"), created.getPassword());
        assertEquals(0, created.getVersion());
        assertFalse(created.getIsAdmin());
        assertNull(created.getStatus());
        assertTrue(created.getCreateTime() >= before && created.getCreateTime() <= after);
        assertEquals(created.getCreateTime(), created.getLastLoginTime());
        verify(searchEngineService).newUserInit(7);
    }

    @Test
    void testCreateDuplicateUsernameReturnsClearFormError() {
        doThrow(new DuplicateKeyException("Duplicate entry 'new_user' for key 'user.userNameIndex'"))
                .when(userDao).addOne(org.mockito.ArgumentMatchers.any(User.class));

        FormDataException e = assertThrows(FormDataException.class,
                () -> userManageService.create(buildCreateBody("new_user", "new@test.com", "secret1")));

        assertEquals("用户名已存在", e.getMessage());
        verify(searchEngineService, never()).newUserInit(anyInt());
    }

    @Test
    void testCreateDuplicateEmailReturnsClearFormError() {
        doThrow(new DuplicateKeyException("Duplicate entry 'new@test.com' for key 'user.emailIndex'"))
                .when(userDao).addOne(org.mockito.ArgumentMatchers.any(User.class));

        FormDataException e = assertThrows(FormDataException.class,
                () -> userManageService.create(buildCreateBody("new_user", "new@test.com", "secret1")));

        assertEquals("邮箱已存在", e.getMessage());
        verify(searchEngineService, never()).newUserInit(anyInt());
    }

    @Test
    void testUpdateProfileOnlyWritesUsernameAndEmail() {
        User target = buildUser(2, 1, true);
        target.setPassword("existing-password");
        when(userDao.selectByUserIdForUpdate(2)).thenReturn(target);
        UserUpdateBody body = buildUpdateBody(2, "updated_user", "updated@test.com");

        userManageService.updateProfile(body);

        verify(userDao).selectByUserIdForUpdate(2);
        verify(userDao).updateProfile(2, "updated_user", "updated@test.com");
        verifyNoMoreInteractions(userDao);
    }

    @Test
    void testUpdateProfileTargetNotExist() {
        when(userDao.selectByUserIdForUpdate(9)).thenReturn(null);

        FormDataException e = assertThrows(FormDataException.class,
                () -> userManageService.updateProfile(buildUpdateBody(9, "updated_user", "updated@test.com")));

        assertEquals("用户不存在", e.getMessage());
        verify(userDao, never()).updateProfile(anyInt(), org.mockito.ArgumentMatchers.anyString(),
                org.mockito.ArgumentMatchers.anyString());
    }

    @Test
    void testUpdateProfileDuplicateEmailReturnsClearFormError() {
        when(userDao.selectByUserIdForUpdate(2)).thenReturn(buildUser(2, 1, false));
        doThrow(new DuplicateKeyException("Duplicate entry 'updated@test.com' for key 'user.emailIndex'"))
                .when(userDao).updateProfile(2, "updated_user", "updated@test.com");

        FormDataException e = assertThrows(FormDataException.class,
                () -> userManageService.updateProfile(buildUpdateBody(2, "updated_user", "updated@test.com")));

        assertEquals("邮箱已存在", e.getMessage());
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
    void testDeleteNormalUserUsesStableLockOrder() {
        mockLockedTarget(buildUser(2, 1, false), List.of(1));

        userManageService.delete(2);

        InOrder order = inOrder(userDao);
        order.verify(userDao).selectEnabledAdminIdsForUpdate();
        order.verify(userDao).selectByUserIdForUpdate(2);
        order.verify(userDao).deleteByUserId(2);
    }

    @Test
    void testDeleteTargetNotExist() {
        when(userDao.selectEnabledAdminIdsForUpdate()).thenReturn(List.of(1));
        when(userDao.selectByUserIdForUpdate(9)).thenReturn(null);

        FormDataException e = assertThrows(FormDataException.class, () -> userManageService.delete(9));

        assertEquals("用户不存在", e.getMessage());
        verify(userDao, never()).deleteByUserId(anyInt());
    }

    @Test
    void testDeleteLastEnabledAdminRejected() {
        mockLockedTarget(buildUser(2, 1, true), List.of(2));

        CustomException e = assertThrows(CustomException.class, () -> userManageService.delete(2));

        assertEquals(LAST_ADMIN_MESSAGE, e.getMessage());
        verify(userDao, never()).deleteByUserId(anyInt());
    }

    @Test
    void testDeleteDisabledAdminWhenAnotherEnabledAdminExists() {
        mockLockedTarget(buildUser(2, 0, true), List.of(1));

        userManageService.delete(2);

        verify(userDao).deleteByUserId(2);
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

    private UserCreateBody buildCreateBody(String username, String email, String password) {
        UserCreateBody body = new UserCreateBody();
        body.setUsername(username);
        body.setEmail(email);
        body.setPassword(password);
        return body;
    }

    private UserUpdateBody buildUpdateBody(int userId, String username, String email) {
        UserUpdateBody body = new UserUpdateBody();
        body.setUserId(userId);
        body.setUsername(username);
        body.setEmail(email);
        return body;
    }
}
