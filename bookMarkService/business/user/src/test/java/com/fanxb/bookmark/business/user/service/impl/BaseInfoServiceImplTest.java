package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.entity.SearchEngine;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.business.user.vo.EmailUpdateBody;
import com.fanxb.bookmark.business.user.vo.UpdatePasswordBody;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.entity.po.User;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.*;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.dao.DuplicateKeyException;

import java.util.List;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;

/** @author fanxb */
class BaseInfoServiceImplTest {
    private final UserDao dao = mock(UserDao.class);
    private final SearchEngineService engines = mock(SearchEngineService.class);
    private final BaseInfoServiceImpl service = new BaseInfoServiceImpl(dao, engines);
    private final User user = new User();

    @BeforeEach
    void setUp() {
        UserContext context = new UserContext();
        context.setUserId(2);
        UserContextHolder.set(context);
        user.setPassword(HashUtil.getPassword("old123"));
        user.setEmail("old@example.invalid");
    }

    @AfterEach
    void clear() {
        UserContextHolder.remove();
    }

    @Test
    void changePasswordRequiresCurrentPassword() {
        when(dao.selectByUserIdForUpdate(2)).thenReturn(user);
        UpdatePasswordBody body = new UpdatePasswordBody();
        body.setPassword("new123");
        assertThrows(CustomException.class, () -> service.changePassword(body));
        verify(dao, never()).updatePasswordByUserId(anyInt(), anyString());
        body.setOldPassword("old123");
        service.changePassword(body);
        verify(dao).updatePasswordByUserId(2, HashUtil.getPassword("new123"));
    }

    @Test
    void rejectsDuplicateUsername() {
        doThrow(new DuplicateKeyException("duplicate")).when(dao).updateUsernameByUserId(2, "other");
        assertThrows(CustomException.class, () -> service.updateUsername("other"));
    }

    @Test
    void legacyPreferenceOnlyChangesSelectedEngine() {
        when(engines.list()).thenReturn(List.of(new SearchEngine().setId(7).setIcon("icon-bing")));
        service.changeDefaultSearchEngine("bing");
        verify(engines).setChecked(7);
        verifyNoInteractions(dao);
    }

    @Test
    void verificationBoundToUserAndBothAddresses() {
        when(dao.selectByUserIdOrGithubId(2, null)).thenReturn(user);
        EmailUpdateBody body = new EmailUpdateBody();
        body.setOldPassword("old123");
        body.setEmail("new@example.invalid");
        try (var mail = mockStatic(MailUtil.class); var redis = mockStatic(RedisUtil.class)) {
            service.updateEmail(body);
            mail.verify(() -> MailUtil.sendMail(any(), eq(true)));
            ArgumentCaptor<String> data = ArgumentCaptor.forClass(String.class);
            redis.verify(() -> RedisUtil.set(anyString(), data.capture(), eq((long) TimeUtil.DAY_MS)));
            redis.when(() -> RedisUtil.get(anyString(), any())).thenAnswer(inv ->
                    JsonUtil.string2Obj(data.getValue(), (Class<?>) inv.getArgument(1)));
            when(dao.updateEmailByUserId(2, user.getEmail(), body.getEmail())).thenReturn(0).thenReturn(1);
            assertThrows(CustomException.class, () -> service.verifyEmail("test"));
            service.verifyEmail("test");
            redis.verify(() -> RedisUtil.delete("update_email_test"));
        }
    }

    @Test
    void rejectsWrongPasswordBeforeMailOrWrite() {
        when(dao.selectByUserIdOrGithubId(2, null)).thenReturn(user);
        try (var mail = mockStatic(MailUtil.class)) {
            assertThrows(CustomException.class, () -> service.updateEmail(new EmailUpdateBody()));
            mail.verifyNoInteractions();
            verify(dao, never()).updateNewEmailByUserId(anyInt(), any());
        }
    }
}
