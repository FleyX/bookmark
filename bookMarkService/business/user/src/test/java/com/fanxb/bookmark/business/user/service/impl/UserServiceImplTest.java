package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.api.BookmarkApi;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.vo.LoginBody;
import com.fanxb.bookmark.business.user.vo.RegisterBody;
import com.fanxb.bookmark.common.constant.RedisConstant;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.util.UserContextHolder;
import org.springframework.data.redis.core.script.RedisScript;
import java.util.List;
import java.util.Date;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.service.UserStateService;
import com.fanxb.bookmark.common.exception.FormDataException;
import com.fanxb.bookmark.common.util.HashUtil;
import com.fanxb.bookmark.common.util.JwtUtil;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.MockedStatic;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.test.util.ReflectionTestUtils;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.mockStatic;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

/**
 * 类功能简述：用户注册默认普通身份、登录禁用校验单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class UserServiceImplTest {

    @Mock
    private UserDao userDao;

    @Mock
    private StringRedisTemplate redisTemplate;

    @Mock
    private ValueOperations<String, String> valueOperations;

    @Mock
    private BookmarkApi bookmarkApi;

    @Mock
    private UserStateService userStateService;

    @Mock
    private SearchEngineService searchEngineService;

    private UserServiceImpl userService;

    @BeforeEach
    void setUp() {
        userService = new UserServiceImpl(userDao, redisTemplate, bookmarkApi, userStateService);
        ReflectionTestUtils.setField(userService, "searchEngineService", searchEngineService);
    }

    @Test
    void testInitializeAdminUsesDeploymentPasswordOnlyOnEmptyDatabase() {
        String password = "First_login_12";
        ReflectionTestUtils.setField(userService, "initialAdminPassword", password);
        mockUserInsert();
        assertNull(userService.initializeAdmin());
        ArgumentCaptor<User> captor = ArgumentCaptor.forClass(User.class);
        verify(userDao).addOne(captor.capture());
        assertTrue(captor.getValue().getIsAdmin());
        assertEquals(HashUtil.getPassword(password), captor.getValue().getPassword());
        verify(searchEngineService).newUserInit(1);
    }

    @Test
    void testInitializeAdminDoesNotNeedPasswordForExistingUsers() {
        ReflectionTestUtils.setField(userService, "initialAdminPassword", "");
        when(userDao.countUser(null)).thenReturn(1L);
        assertNull(userService.initializeAdmin());
        verify(userDao, never()).addOne(any());
    }

    @Test
    void testInitializeAdminRejectsEmptyOrInvalidPassword() {
        ReflectionTestUtils.setField(userService, "initialAdminPassword", "");
        assertThrows(IllegalStateException.class, userService::initializeAdmin);
        ReflectionTestUtils.setField(userService, "initialAdminPassword", "invalid!");
        assertThrows(IllegalStateException.class, userService::initializeAdmin);
        verify(userDao, never()).addOne(any());
    }

    @Test
    void testRegisterDefaultsToNormalUser() {
        RegisterBody body = buildBody();
        when(userDao.selectByUsernameOrEmail("user1", "user1@test.com")).thenReturn(null);
        mockUserInsert();

        try (MockedStatic<JwtUtil> jwtUtil = mockStatic(JwtUtil.class)) {
            jwtUtil.when(() -> JwtUtil.encode(anyMap(), anyString(), anyLong())).thenReturn("token");
            assertEquals("token", userService.register(body));
        }

        ArgumentCaptor<User> captor = ArgumentCaptor.forClass(User.class);
        verify(userDao).addOne(captor.capture());
        assertFalse(captor.getValue().getIsAdmin());
        verify(searchEngineService).newUserInit(1);
    }

    @Test
    void testDisabledUserLoginRejected() {
        String key = RedisConstant.getUserFailCountKey("user1");
        when(redisTemplate.opsForValue()).thenReturn(valueOperations);
        when(valueOperations.get(key)).thenReturn(null);
        User user = new User();
        user.setUserId(1);
        user.setPassword(HashUtil.getPassword("123456"));
        user.setStatus(0);
        when(userDao.selectByUsernameOrEmail("user1", "user1")).thenReturn(user);

        LoginBody body = new LoginBody();
        body.setStr("user1");
        body.setPassword("123456");

        FormDataException e = assertThrows(FormDataException.class, () -> userService.login(body));
        assertEquals("账号已被禁用，请联系管理员", e.getMessage());
        verify(redisTemplate, never()).delete(anyString());
        verify(userDao, never()).updateLastLoginTime(anyLong(), anyInt());
    }

    @Test
    void testGetUserInfoReturnsAdminIdentity() {
        User user = new User();
        user.setUserId(1);
        user.setPassword("hashed");
        user.setIsAdmin(true);
        when(userDao.selectByUserIdOrGithubId(1, null)).thenReturn(user);

        User res = userService.getUserInfo(1);

        assertTrue(res.getIsAdmin());
        assertFalse(res.getNoPassword());
    }

    @Test
    void testDuplicateNameIgnoringCaseRejectsRegistration() {
        User existing = new User();
        existing.setUsername("USER1");
        when(userDao.selectByUsernameOrEmail("user1", "user1@test.com")).thenReturn(existing);
        assertThrows(FormDataException.class, () -> userService.register(buildBody()));
        verify(userDao, never()).addOne(any());
    }

    @Test
    void testResetConsumesCodeOnceAndInvalidatesOldSessions() {
        RegisterBody body = buildBody();
        body.setAuthCode("654321");
        User user = new User();
        user.setUserId(7);
        user.setUsername(body.getUsername());
        user.setEmail(body.getEmail());
        when(userDao.selectByUsernameOrEmail(null, body.getEmail())).thenReturn(user);
        when(redisTemplate.execute(any(RedisScript.class), eq(List.of(CommonConstant.authCodeKey(body.getEmail()))),
                eq(body.getAuthCode()))).thenReturn(1L, 0L);

        userService.resetPassword(body);
        assertThrows(FormDataException.class, () -> userService.resetPassword(body));
        verify(userDao).resetPassword(HashUtil.getPassword(body.getPassword()), body.getEmail());
        verify(userStateService).markPasswordReset(7);
        verify(redisTemplate).delete(List.of(RedisConstant.getUserFailCountKey(body.getUsername()), RedisConstant.getUserFailCountKey(body.getEmail())));
    }

    @Test
    void testInvalidResetNeverUpdatesPassword() {
        RegisterBody body = buildBody();
        body.setPassword("");
        assertThrows(FormDataException.class, () -> userService.resetPassword(body));
        verify(userDao, never()).resetPassword(any(), any());
        verify(userStateService, never()).markPasswordReset(anyInt());
    }

    @Test
    void testLogoutRevokesOnlyWebSession() {
        UserContext context = new UserContext();
        context.setUserId(9);
        context.setSessionId("web");
        context.setJwtExpiresAt(new Date(System.currentTimeMillis() + 60000));
        UserContextHolder.set(context);
        try (MockedStatic<JwtUtil> jwtUtil = mockStatic(JwtUtil.class)) {
            jwtUtil.when(() -> JwtUtil.encode(anyMap(), anyString(), anyLong())).thenReturn("plugin");
            assertEquals("plugin", userService.pluginSession());
            userService.logout();
            verify(userStateService).revokeSession("web", context.getJwtExpiresAt());
        } finally {
            UserContextHolder.remove();
        }
    }

    private void mockUserInsert() {
        doAnswer(invocation -> {
            User user = invocation.getArgument(0);
            user.setUserId(1);
            return null;
        }).when(userDao).addOne(any(User.class));
    }

    private RegisterBody buildBody() {
        RegisterBody body = new RegisterBody();
        body.setUsername("user1");
        body.setEmail("user1@test.com");
        body.setPassword("123456");
        return body;
    }
}
