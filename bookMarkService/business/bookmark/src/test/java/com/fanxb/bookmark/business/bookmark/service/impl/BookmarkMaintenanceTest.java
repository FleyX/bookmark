package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.HostIconDao;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.List;
import java.util.Set;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.verifyNoMoreInteractions;
import static org.mockito.Mockito.when;

/**
 * 书签运维单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class BookmarkMaintenanceTest {

    @Mock
    private BookmarkDao bookmarkDao;
    @Mock
    private UserApi userApi;
    @Mock
    private HostIconDao hostIconDao;
    @Mock
    private PinYinService pinYinService;
    @InjectMocks
    private BookmarkServiceImpl service;

    @Test
    void inspectionChecksEveryDirectoryAndDeletionIsScopedToCurrentInvalidRecords() {
        Bookmark root = node(1, "", true);
        Bookmark child = node(10, ".1", true);
        Bookmark normal = node(11, ".1.10", false);
        Bookmark orphan = node(12, ".9", true);
        Bookmark nested = node(13, ".9.12", false);
        Bookmark wrongType = node(14, ".1.10.11", false);
        Bookmark wrongAncestor = node(15, ".8.10", false);
        Bookmark malformed = node(16, ".broken", false);
        when(bookmarkDao.selectBookmarkIdPathByUserId(7, false)).thenReturn(
                List.of(root, child, normal, orphan, nested, wrongType, wrongAncestor, malformed));

        assertEquals(Set.of(".9", ".9.12", ".1.10.11", ".8.10", ".broken"), service.dealBadBookmark(false, 7));
        verify(bookmarkDao).selectBookmarkIdPathByUserId(7, false);
        verifyNoMoreInteractions(bookmarkDao);
        verifyNoInteractions(userApi);

        // 检查后已修复的节点不能删除，按清理时锁定的数据重新判断。
        orphan.setPath("");
        nested.setPath(".12");
        when(bookmarkDao.selectBookmarkIdPathByUserId(7, true)).thenReturn(
                List.of(root, child, normal, orphan, nested, wrongType, wrongAncestor, malformed));
        assertEquals(Set.of(".1.10.11", ".8.10", ".broken"), service.dealBadBookmark(true, 7));
        verify(bookmarkDao).selectBookmarkIdPathByUserId(7, true);
        verify(bookmarkDao).deleteUserBookmark(7, List.of(14, 15, 16));
        verifyNoMoreInteractions(bookmarkDao);
        verify(userApi).versionPlus(7);
    }

    @Test
    void noIssuesCausesNoWrites() {
        when(bookmarkDao.selectBookmarkIdPathByUserId(7, true)).thenReturn(List.of(node(2, "", false)));
        assertEquals(Set.of(), service.dealBadBookmark(true, 7));
        verify(bookmarkDao).selectBookmarkIdPathByUserId(7, true);
        verifyNoMoreInteractions(bookmarkDao);
        verifyNoInteractions(userApi);
    }

    @Test
    void iconUpdateAdvancesPastFailuresAndInvalidatesOnlyWrittenPages() {
        Bookmark first = node(8, "", false);
        Bookmark last = node(120, "", false);
        when(bookmarkDao.selectUserNoIcon(7, 0, 100)).thenReturn(List.of(first, node(109, "", false)));
        when(bookmarkDao.selectUserNoIcon(7, 109, 100)).thenReturn(List.of(last));
        first.setUrl("https://example.test/one");
        last.setUrl("https://example.test/two");
        when(hostIconDao.selectByHost("example.test")).thenReturn("/example.png");
        when(bookmarkDao.fillMissingIcons(7, List.of(first))).thenReturn(1);

        service.updateUserBookmarkIcon(7);

        assertEquals("/example.png", first.getIcon());
        assertEquals("/example.png", last.getIcon());
        verify(bookmarkDao).fillMissingIcons(7, List.of(first));
        verify(bookmarkDao).fillMissingIcons(7, List.of(last));
        verify(bookmarkDao).selectUserNoIcon(7, 120, 100);
        verify(userApi).versionPlus(7);
    }

    @Test
    void iconPathMayHaveNoExtension() {
        assertEquals(".png", BookmarkServiceImpl.iconExtension("/icon"));
        assertEquals(".ico", BookmarkServiceImpl.iconExtension("/favicon.ico"));
    }

    private Bookmark node(int id, String path, boolean folder) {
        Bookmark bookmark = new Bookmark();
        bookmark.setBookmarkId(id);
        bookmark.setPath(path);
        bookmark.setType(folder ? Bookmark.FOLDER_TYPE : Bookmark.BOOKMARK_TYPE);
        return bookmark;
    }
}
