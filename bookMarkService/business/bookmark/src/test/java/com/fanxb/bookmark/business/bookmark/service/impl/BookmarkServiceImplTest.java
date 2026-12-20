package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.HostIconDao;
import com.fanxb.bookmark.business.bookmark.entity.MoveNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSnapshotVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkUpdateVo;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.RedisUtil;
import com.fanxb.bookmark.common.util.UserContextHolder;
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
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.inOrder;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.mockStatic;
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
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(bookmark);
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
        when(bookmarkDao.selectForUpdate(7, 12)).thenReturn(folder);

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

    @Test
    void editKeepsOtherTabsUrlAndRebuildsTheSearchKey() {
        Bookmark saved = new Bookmark(7, "", "旧标题", "https://example.com/new", "", 1L, 1);
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(saved);
        when(hostIconDao.selectByHost("example.com")).thenReturn("/icons/example.png");
        Bookmark edit = new Bookmark(7, "", "新标题", null, "", 1L, 1);
        edit.setBookmarkId(11);

        assertEquals(saved.getUrl(), bookmarkService.updateOne(7, edit).getUrl());
        verify(pinYinService).changeBookmark(edit);
        verify(bookmarkDao).editBookmark(edit);
    }

    @Test
    void editDeletedNodeFailsWithoutWritesOrIconRequest() {
        Bookmark edit = new Bookmark(7, "", "新标题", "https://example.com", "", 1L, 1);
        edit.setBookmarkId(11);
        assertThrows(CustomException.class, () -> bookmarkService.updateOne(7, edit));
        verify(bookmarkDao, never()).editBookmark(any());
        verifyNoInteractions(hostIconDao, pinYinService, userApi);
    }

    @Test
    void cannotAddBelowRemovedOrMovedFolder() {
        UserContext user = new UserContext();
        user.setUserId(7);
        UserContextHolder.set(user);
        try {
            when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(null);
            when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(folder(11, ".12"));
            for (String path : List.of(".10", ".11", ".%", "11")) {
                Bookmark child = folder(13, path);
                assertThrows(CustomException.class, () -> bookmarkService.addOne(child));
            }
            verify(bookmarkDao, never()).insertOne(any());
            verifyNoInteractions(hostIconDao, pinYinService, userApi);
        } finally {
            UserContextHolder.remove();
        }
    }

    @Test
    void batchDeleteRejectsStaleFolderAndFolderPassedAsLeafBeforeAnyDelete() {
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(folder(11, ""));
        when(bookmarkDao.selectForUpdate(7, 12)).thenReturn(folder(12, ".13"));
        assertThrows(CustomException.class, () -> bookmarkService.batchDelete(7, List.of(".11", ".12"), List.of()));
        assertThrows(CustomException.class, () -> bookmarkService.batchDelete(7, List.of(), List.of(11)));

        verify(bookmarkDao, never()).deleteUserFolder(anyInt(), any());
        verify(bookmarkDao, never()).deleteUserBookmark(anyInt(), any());
        verifyNoInteractions(userApi);
    }

    @Test
    void batchDeleteRemovesFolderAndLeafTogether() {
        when(bookmarkDao.getLeafIdsForUpdate(7, List.of(21))).thenReturn(List.of(21));
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(folder(11, ""));
        when(bookmarkDao.getChildrenBookmarkId(7, ".11")).thenReturn(List.of(22));
        try (var redis = mockStatic(RedisUtil.class)) {
            bookmarkService.batchDelete(7, List.of(".11"), List.of(21));
        }
        verify(bookmarkDao).deleteUserFolder(7, ".11");
        verify(bookmarkDao).deleteUserBookmark(7, List.of(21, 11));
        verify(userApi).versionPlus(7);
    }

    @Test
    void moveRejectsCyclesMissingOrNonFolderTargetsAndStaleSourceWithoutWrites() {
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(folder(11, ""));
        when(bookmarkDao.selectForUpdate(7, 12)).thenReturn(folder(12, ".11"));
        when(bookmarkDao.selectForUpdate(7, 13)).thenReturn(null);
        when(bookmarkDao.selectForUpdate(7, 14)).thenReturn(new Bookmark(7, "", "链接", "https://example.org", "", 1L, 1));
        for (String target : List.of(".11", ".11.12", ".13", ".14", ".12")) {
            assertThrows(CustomException.class, () -> bookmarkService.moveNode(7, move("", target, 2)));
        }
        assertThrows(CustomException.class, () -> bookmarkService.moveNode(7, move(".10", "", 2)));
        verify(bookmarkDao, never()).sortPlus(anyInt(), any(), anyInt());
        verify(bookmarkDao, never()).updateChildrenPath(anyInt(), any(), any());
        verify(bookmarkDao, never()).updatePathAndSort(anyInt(), anyInt(), any(), anyInt());
        verifyNoInteractions(userApi);
    }

    @Test
    void moveFolderAppendsAfterLastChildAndAllowsSharedNumericPrefix() {
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(folder(11, ""));
        when(bookmarkDao.selectForUpdate(7, 110)).thenReturn(folder(110, ""));
        when(bookmarkDao.selectMaxSort(7, ".110")).thenReturn(5);

        bookmarkService.moveNode(7, move("", ".110", -1));

        verify(bookmarkDao).updateChildrenPath(7, ".11", ".110.11");
        verify(bookmarkDao).updatePathAndSort(7, 11, ".110", 6);
        verify(userApi).versionPlus(7);
    }

    @Test
    void reorderOnlyChangesSiblingSort() {
        when(bookmarkDao.selectForUpdate(7, 11)).thenReturn(folder(11, ""));
        bookmarkService.moveNode(7, move("", "", 3));
        verify(bookmarkDao).sortPlus(7, "", 3);
        verify(bookmarkDao).updatePathAndSort(7, 11, "", 3);
        verify(bookmarkDao, never()).updateChildrenPath(anyInt(), any(), any());
        verify(userApi).versionPlus(7);
    }

    private Bookmark folder(int id, String path) {
        Bookmark folder = new Bookmark(7, path, "目录", 1L, 1);
        folder.setBookmarkId(id);
        return folder;
    }

    private MoveNodeBody move(String source, String target, int sort) {
        MoveNodeBody body = new MoveNodeBody();
        body.setBookmarkId(11);
        body.setSourcePath(source);
        body.setTargetPath(target);
        body.setSort(sort);
        return body;
    }
}
