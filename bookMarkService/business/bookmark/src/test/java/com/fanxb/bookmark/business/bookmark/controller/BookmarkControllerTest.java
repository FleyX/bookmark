package com.fanxb.bookmark.business.bookmark.controller;

import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkUpdateVo;
import com.fanxb.bookmark.business.bookmark.service.BookmarkService;
import com.fanxb.bookmark.common.entity.Result;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.util.UserContextHolder;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.test.util.ReflectionTestUtils;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.same;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

/**
 * 书签编辑响应契约单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class BookmarkControllerTest {

    @Mock
    private BookmarkService bookmarkService;

    private BookmarkController bookmarkController;

    @BeforeEach
    void setUp() {
        bookmarkController = new BookmarkController();
        ReflectionTestUtils.setField(bookmarkController, "bookmarkService", bookmarkService);
        UserContext context = new UserContext();
        context.setUserId(7);
        UserContextHolder.set(context);
    }

    @AfterEach
    void tearDown() {
        UserContextHolder.remove();
    }

    @Test
    void legacyUpdateResponseStillReturnsOnlyTheIcon() {
        Bookmark bookmark = new Bookmark();
        BookmarkUpdateVo updated = new BookmarkUpdateVo(11, "新标题", "https://example.com",
                "/icons/example.png", "新标题||xintiaoti||xt||https://example.com");
        when(bookmarkService.updateOne(7, bookmark)).thenReturn(updated);

        Result result = bookmarkController.editCurrentUserBookmark(bookmark, false);

        assertEquals("/icons/example.png", result.getData());
        verify(bookmarkService).updateOne(eq(7), same(bookmark));
    }

    @Test
    void detailUpdateResponseReturnsTheImmediateBookmarkData() {
        Bookmark bookmark = new Bookmark();
        BookmarkUpdateVo updated = new BookmarkUpdateVo(11, "新标题", "https://example.com",
                "/icons/example.png", "新标题||xintiaoti||xt||https://example.com");
        when(bookmarkService.updateOne(7, bookmark)).thenReturn(updated);

        Result result = bookmarkController.editCurrentUserBookmark(bookmark, true);

        assertSame(updated, result.getData());
        verify(bookmarkService).updateOne(eq(7), same(bookmark));
    }
}
