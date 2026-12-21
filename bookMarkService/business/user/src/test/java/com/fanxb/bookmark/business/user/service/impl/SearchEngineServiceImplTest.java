package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.user.dao.SearchEngineDao;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.entity.SearchEngine;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.UserContextHolder;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;

/** @author fanxb */
class SearchEngineServiceImplTest {
    private final SearchEngineDao dao = mock(SearchEngineDao.class);
    private final UserDao users = mock(UserDao.class);
    private final SearchEngineServiceImpl service = new SearchEngineServiceImpl(dao, users);
    private final SearchEngine request = new SearchEngine().setName("搜索").setUrl("https://example.invalid/?q=%s")
            .setIcon("icon-qita").setId(1).setUserId(9).setChecked(1);

    @BeforeEach
    void setUp() {
        UserContext context = new UserContext();
        context.setUserId(2);
        UserContextHolder.set(context);
    }

    @AfterEach
    void clear() {
        UserContextHolder.remove();
    }

    @Test
    void insertChecksTemplateAndResetsOwnerAndDefault() {
        for (String url : new String[]{"https://example.invalid", "not a link %s", "file:///path/%s", "https://example.invalid/%s" + "x".repeat(500)}) {
            assertThrows(CustomException.class, () -> service.insertOne(request.setUrl(url)));
        }
        verifyNoInteractions(dao);
        service.insertOne(request.setUrl("http://localhost/q=%s"));
        verify(dao).insert(request);
        assertNull(request.getId());
        assertEquals(2, request.getUserId());
        assertEquals(0, request.getChecked());
    }

    @Test
    void staleEditDoesNotRevertDefaultOrOwner() {
        SearchEngine current = new SearchEngine().setUserId(2).setId(1).setChecked(0);
        when(dao.selectById(1)).thenReturn(current);
        service.editOne(request);
        verify(dao).updateById(current);
        assertEquals(2, current.getUserId());
        assertEquals(0, current.getChecked());
        assertEquals(request.getUrl(), current.getUrl());
    }

    @Test
    void missingOrForeignTargetCannotClearDefault() {
        when(dao.selectById(1)).thenReturn(null).thenReturn(request);
        assertThrows(CustomException.class, () -> service.setChecked(1));
        assertThrows(CustomException.class, () -> service.setChecked(1));
        verify(dao, times(2)).selectById(1);
        verifyNoMoreInteractions(dao);
    }

    @Test
    void defaultCannotBeDeleted() {
        when(dao.selectById(1)).thenReturn(request.setUserId(2));
        assertThrows(CustomException.class, () -> service.deleteOne(1));
        verify(dao, never()).deleteById(1);
    }
}
