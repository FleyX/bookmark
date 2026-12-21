package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.PinBookmarkDao;
import com.fanxb.bookmark.business.bookmark.entity.po.PInBookmarkPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.HomePinItemVo;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.UserContextHolder;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import java.util.Collections;
import java.util.List;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;

/** @author fanxb */
class HomePinServiceImplTest {
    private final PinBookmarkDao pins = mock(PinBookmarkDao.class);
    private final BookmarkDao bookmarks = mock(BookmarkDao.class);
    private final HomePinServiceImpl service = new HomePinServiceImpl(pins, bookmarks);
    private final PInBookmarkPo request = new PInBookmarkPo().setBookmarkId(3).setUserId(9).setId(8);
    private final Bookmark item = new Bookmark();

    @BeforeEach
    void setUp() {
        UserContext context = new UserContext();
        context.setUserId(1);
        UserContextHolder.set(context);
        item.setType(Bookmark.BOOKMARK_TYPE);
        when(pins.lockOwner(1)).thenReturn(1);
    }

    @AfterEach
    void clear() {
        UserContextHolder.remove();
    }

    @Test
    void addUsesSessionAndServerOrder() {
        when(bookmarks.selectForUpdate(1, 3)).thenReturn(item);
        when(pins.getUserMaxSort(1)).thenReturn(5);
        PInBookmarkPo result = service.addOne(request);
        assertEquals(1, result.getUserId());
        assertEquals(0, result.getId());
        assertEquals(6, result.getSort());
        verify(pins).insert(result);
    }

    @Test
    void missingOrFolderNotPinned() {
        assertThrows(CustomException.class, () -> service.addOne(request));
        item.setType(Bookmark.FOLDER_TYPE);
        when(bookmarks.selectForUpdate(1, 3)).thenReturn(item);
        assertThrows(CustomException.class, () -> service.addOne(request));
        verify(pins, never()).insert(any(PInBookmarkPo.class));
    }

    @Test
    void duplicateAndTwentyFirstRejected() {
        when(bookmarks.selectForUpdate(1, 3)).thenReturn(item);
        when(pins.selectUserPin(1)).thenReturn(List.of(new HomePinItemVo().setBookmarkId(3)))
                .thenReturn(Collections.nCopies(20, new HomePinItemVo()));
        assertThrows(CustomException.class, () -> service.addOne(request));
        assertThrows(CustomException.class, () -> service.addOne(request));
        verify(pins, never()).insert(any(PInBookmarkPo.class));
    }

    @Test
    void removeOnlyCurrentUsersPin() {
        service.delete(6);
        verify(pins).deleteOwned(1, 6);
        verifyNoInteractions(bookmarks);
    }
}
