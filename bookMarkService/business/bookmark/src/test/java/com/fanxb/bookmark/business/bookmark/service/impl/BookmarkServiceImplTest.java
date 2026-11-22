package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.HostIconDao;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSnapshotVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkUpdateVo;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.transaction.annotation.Isolation;
import org.springframework.transaction.annotation.Transactional;

import java.lang.reflect.Method;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

/**
 * 书签快照及异步图标版本失效单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class BookmarkServiceImplTest {

    @Mock
    private BookmarkDao bookmarkDao;
    @Mock
    private PinYinService pinYinService;
    @Mock
    private UserApi userApi;
    @Mock
    private HostIconDao hostIconDao;

    private BookmarkServiceImpl bookmarkService;

    @BeforeEach
    void setUp() {
        bookmarkService = new BookmarkServiceImpl(bookmarkDao, pinYinService, userApi, hostIconDao);
    }

    @Test
    void currentUserSnapshotKeepsVersionAndTreeFromSameRead() {
        Bookmark root = new Bookmark(7, "", "根目录", 1L, 1);
        root.setBookmarkId(10);
        Bookmark bookmark = new Bookmark(7, ".10", "示例", "https://example.com", "", 1L, 1);
        bookmark.setBookmarkId(11);
        when(userApi.getVersion(7)).thenReturn(0);
        when(bookmarkDao.getListByUserId(7)).thenReturn(List.of(root, bookmark));

        BookmarkSnapshotVo snapshot = bookmarkService.getCurrentUserSnapshot(7);

        assertEquals(7, snapshot.getUserId());
        assertEquals(0, snapshot.getVersion());
        assertEquals(2, snapshot.getTreeData().size());
        assertEquals(List.of(root), snapshot.getTreeData().get(""));
        assertEquals(List.of(bookmark), snapshot.getTreeData().get(".10"));
        InOrder inOrder = inOrder(userApi, bookmarkDao);
        inOrder.verify(userApi).getVersion(7);
        inOrder.verify(bookmarkDao).getListByUserId(7);
    }

    @Test
    void currentUserSnapshotUsesRepeatableReadReadOnlyTransaction() throws NoSuchMethodException {
        Method method = BookmarkServiceImpl.class.getMethod("getCurrentUserSnapshot", int.class);
        Transactional transactional = method.getAnnotation(Transactional.class);

        assertTrue(transactional.readOnly());
        assertEquals(Isolation.REPEATABLE_READ, transactional.isolation());
    }

    @Test
    void asyncIconUpdateInvalidatesVersion() {
        when(hostIconDao.selectByHost("example.com")).thenReturn("/icons/example.png");

        bookmarkService.updateBookmarkIconAndVersion(11, "https://example.com", 7);

        verify(bookmarkDao).updateIcon(11, "/icons/example.png");
        verify(userApi).versionPlus(7);
    }

    @Test
    void emptyAsyncIconDoesNotInvalidateVersion() {
        bookmarkService.updateBookmarkIconAndVersion(11, "invalid-url", 7);

        verify(bookmarkDao, org.mockito.Mockito.never()).updateIcon(11, "");
        verify(userApi, org.mockito.Mockito.never()).versionPlus(7);
    }

    @Test
    void updateOnePersistsAndReturnsThePinYinSearchKey() {
        Bookmark bookmark = new Bookmark(7, "", "新标题", "https://example.com", "", 1L, 1);
        bookmark.setBookmarkId(11);
        String searchKey = "新标题||xintiaoti||xt||https://example.com";
        when(hostIconDao.selectByHost("example.com")).thenReturn("/icons/example.png");
        when(pinYinService.changeBookmark(bookmark)).thenAnswer(invocation -> {
            Bookmark changed = invocation.getArgument(0);
            changed.setSearchKey(searchKey);
            return changed;
        });

        BookmarkUpdateVo result = bookmarkService.updateOne(7, bookmark);

        assertEquals(searchKey, bookmark.getSearchKey());
        assertEquals(searchKey, result.getSearchKey());
        assertEquals(11, result.getBookmarkId());
        assertEquals("新标题", result.getName());
        assertEquals("https://example.com", result.getUrl());
        assertEquals("/icons/example.png", result.getIcon());
        verify(pinYinService).changeBookmark(bookmark);
        verify(bookmarkDao).editBookmark(bookmark);
        verify(userApi).versionPlus(7);
    }

    @Test
    void updateOneFolderKeepsTheLegacyEditFlow() {
        Bookmark folder = new Bookmark(7, "", "新目录", 1L, 1);
        folder.setBookmarkId(12);

        BookmarkUpdateVo result = bookmarkService.updateOne(7, folder);

        assertEquals(12, result.getBookmarkId());
        assertEquals("新目录", result.getName());
        assertEquals("", result.getUrl());
        assertEquals("", result.getIcon());
        verify(pinYinService, never()).changeBookmark(any());
        verifyNoInteractions(hostIconDao);
        verify(bookmarkDao).editBookmark(folder);
        verify(userApi).versionPlus(7);
    }
}
