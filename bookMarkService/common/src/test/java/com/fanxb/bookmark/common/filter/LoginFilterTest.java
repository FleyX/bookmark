package com.fanxb.bookmark.common.filter;

import com.auth0.jwt.JWT;
import com.auth0.jwt.algorithms.Algorithm;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.dao.CommonUserDao;
import com.fanxb.bookmark.common.permission.PermissionRegistry;
import com.fanxb.bookmark.common.service.LoginUserLogService;
import com.fanxb.bookmark.common.service.UserStateService;
import com.fanxb.bookmark.common.util.JwtUtil;
import com.fanxb.bookmark.common.util.UserContextHolder;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.test.util.ReflectionTestUtils;

import java.io.PrintWriter;
import java.io.StringWriter;
import java.util.Date;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.lenient;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

/**
 * 类功能简述：登录过滤器公共、登录、状态和管理员身份鉴权单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class LoginFilterTest {

    private static final String SECRET = "test-secret";

    private static final String URL_PREFIX = "/bookmark/api";

    @Mock
    private PermissionRegistry permissionRegistry;

    @Mock
    private CommonUserDao commonUserDao;

    @Mock
    private LoginUserLogService loginUserLogService;

    @Mock
    private UserStateService userStateService;

    @Mock
    private HttpServletRequest request;

    @Mock
    private HttpServletResponse response;

    @Mock
    private FilterChain filterChain;

    private LoginFilter loginFilter;

    private StringWriter responseWriter;

    @BeforeEach
    void setUp() throws Exception {
        loginFilter = new LoginFilter(permissionRegistry, commonUserDao, loginUserLogService, userStateService);
        ReflectionTestUtils.setField(loginFilter, "secret", SECRET);
        responseWriter = new StringWriter();
        lenient().when(response.getWriter()).thenReturn(new PrintWriter(responseWriter));
        lenient().when(userStateService.checkUserState(anyInt(), any())).thenReturn(true);
    }

    @Test
    void testPublicUrlPassWithoutDatabaseLookup() throws Exception {
        mockRequest("POST", "/user/login", null);
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of("POST:/user/login"));

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain).doFilter(request, response);
        verify(loginUserLogService, never()).logToRedis();
        verifyNoInteractions(commonUserDao);
        assertTrue(responseWriter.toString().isEmpty());
    }

    @Test
    void testNoJwtReturnNoLogin() throws Exception {
        mockRequest("GET", "/bookmark/currentUser", null);
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of());

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain, never()).doFilter(any(ServletRequest.class), any(ServletResponse.class));
        assertTrue(responseWriter.toString().contains("-1"));
        verifyNoInteractions(commonUserDao);
    }

    @Test
    void testUnregisteredUrlPassAfterAccountLookupWithoutAdminPermission() throws Exception {
        mockRequest("GET", "/bookmark/currentUser", jwt(1));
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of());
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain).doFilter(request, response);
        verify(loginUserLogService).logToRedis();
        verify(commonUserDao).selectAdminStatusByUserId(1);
    }

    @Test
    void testAdminUrlAllowedForEnabledAdmin() throws Exception {
        mockRequest("GET", "/user/manage/page", jwt(1));
        when(permissionRegistry.isAdmin("GET:/user/manage/page")).thenReturn(true);
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(1);

        loginFilter.doFilter(request, response, filterChain);

        verify(commonUserDao).selectAdminStatusByUserId(1);
        verify(filterChain).doFilter(request, response);
        verify(loginUserLogService).logToRedis();
    }

    @Test
    void testDemotedAdminWithExistingJwtRejected() throws Exception {
        mockRequest("GET", "/user/manage/page", jwt(1));
        when(permissionRegistry.isAdmin("GET:/user/manage/page")).thenReturn(true);
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain, never()).doFilter(any(ServletRequest.class), any(ServletResponse.class));
        assertTrue(responseWriter.toString().contains("-3"));
        verify(loginUserLogService, never()).logToRedis();
    }

    @Test
    void testAdminClaimInJwtDoesNotGrantPermission() throws Exception {
        mockRequest("GET", "/user/manage/page", jwtWithAdminClaim(1));
        when(permissionRegistry.isAdmin("GET:/user/manage/page")).thenReturn(true);
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain, never()).doFilter(any(ServletRequest.class), any(ServletResponse.class));
        assertTrue(responseWriter.toString().contains("-3"));
    }

    @Test
    void testAccountLookupAndUserStateAreCheckedBeforePermissionDecision() throws Exception {
        mockRequest("POST", "/user/manage/admin", jwt(1));
        when(permissionRegistry.isAdmin("POST:/user/manage/admin")).thenReturn(true);
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(1);

        loginFilter.doFilter(request, response, filterChain);

        InOrder order = inOrder(userStateService, commonUserDao, loginUserLogService);
        order.verify(commonUserDao).selectAdminStatusByUserId(1);
        order.verify(userStateService).checkUserState(eq(1), any());
        order.verify(loginUserLogService).logToRedis();
    }

    @Test
    void testDisabledUserReturnNoLoginBeforePermissionDecision() throws Exception {
        mockRequest("GET", "/user/manage/page", jwt(1));
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of());
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);
        when(userStateService.checkUserState(eq(1), any())).thenReturn(false);

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain, never()).doFilter(any(ServletRequest.class), any(ServletResponse.class));
        assertTrue(responseWriter.toString().contains("-1"));
        verify(commonUserDao).selectAdminStatusByUserId(1);
    }

    @Test
    void testNewJwtPassUserStateCheck() throws Exception {
        mockRequest("GET", "/bookmark/currentUser", jwt(1));
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of());
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);

        loginFilter.doFilter(request, response, filterChain);

        org.mockito.ArgumentCaptor<Date> captor = org.mockito.ArgumentCaptor.forClass(Date.class);
        verify(userStateService).checkUserState(eq(1), captor.capture());
        assertNotNull(captor.getValue());
        verify(filterChain).doFilter(request, response);
    }

    @Test
    void testHeadUsesSameAdminPolicyAsGet() throws Exception {
        mockRequest("HEAD", "/user/manage/page", jwt(1));
        when(permissionRegistry.isAdmin("GET:/user/manage/page")).thenReturn(true);
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);

        loginFilter.doFilter(request, response, filterChain);

        verify(commonUserDao).selectAdminStatusByUserId(1);
        verify(filterChain, never()).doFilter(request, response);
        assertTrue(responseWriter.toString().contains("-3"));
    }

    @Test
    void testDeletedUserWithExistingJwtReturnNoLogin() throws Exception {
        mockRequest("GET", "/bookmark/currentUser", jwt(1));
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of());
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(null);

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain, never()).doFilter(any(ServletRequest.class), any(ServletResponse.class));
        verify(userStateService, never()).checkUserState(anyInt(), any());
        verify(loginUserLogService, never()).logToRedis();
        assertTrue(responseWriter.toString().contains("-1"));
    }

    @Test
    void testDeletedUserWithExistingJwtPassesPublicUrlWithoutUserContext() throws Exception {
        mockRequest("GET", "/home/pin", jwt(1));
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of("GET:/home/pin"));
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(null);
        doAnswer(invocation -> {
            assertNull(UserContextHolder.get());
            return null;
        }).when(filterChain).doFilter(request, response);

        loginFilter.doFilter(request, response, filterChain);

        verify(filterChain).doFilter(request, response);
        verify(userStateService, never()).checkUserState(anyInt(), any());
        verify(loginUserLogService, never()).logToRedis();
        assertTrue(responseWriter.toString().isEmpty());
    }

    @Test
    void testRevokedSessionCannotReadProtectedDataOrPrivatePins() throws Exception {
        String token = jwt(1);
        String session = JwtUtil.decode(token, SECRET).get("jti").asString();
        when(userStateService.isSessionRevoked(session)).thenReturn(true);
        when(commonUserDao.selectAdminStatusByUserId(1)).thenReturn(0);
        when(permissionRegistry.getPublicPatterns()).thenReturn(List.of("GET:/home/pin"));
        mockRequest("GET", "/bookmark/currentUser/snapshot", token);
        loginFilter.doFilter(request, response, filterChain);
        verifyNoInteractions(filterChain);
        assertTrue(responseWriter.toString().contains("-1"));

        mockRequest("GET", "/home/pin", token);
        doAnswer(invocation -> {
            assertNull(UserContextHolder.get());
            return null;
        }).when(filterChain).doFilter(request, response);
        loginFilter.doFilter(request, response, filterChain);
        verify(filterChain).doFilter(request, response);
    }

    private void mockRequest(String method, String uri, String jwt) {
        when(request.getMethod()).thenReturn(method);
        when(request.getContextPath()).thenReturn(URL_PREFIX);
        when(request.getRequestURI()).thenReturn(URL_PREFIX + uri);
        when(request.getHeader(CommonConstant.JWT_KEY)).thenReturn(jwt);
    }

    private String jwt(int userId) {
        return JwtUtil.encode(Map.of("userId", String.valueOf(userId)), SECRET, 3600_000L);
    }

    private String jwtWithAdminClaim(int userId) {
        return JWT.create()
                .withIssuedAt(new Date())
                .withExpiresAt(new Date(System.currentTimeMillis() + 3600_000L))
                .withClaim("userId", String.valueOf(userId))
                .withClaim("isAdmin", true)
                .sign(Algorithm.HMAC256(SECRET));
    }
}
