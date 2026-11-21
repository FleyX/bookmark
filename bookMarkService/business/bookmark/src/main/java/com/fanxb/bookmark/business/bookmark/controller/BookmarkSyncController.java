package com.fanxb.bookmark.business.bookmark.controller;

import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.service.BookmarkSyncService;
import com.fanxb.bookmark.common.entity.Result;
import com.fanxb.bookmark.common.util.UserContextHolder;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Chrome 书签同步接口
 *
 * @author fanxb
 */
@RestController
@RequestMapping("/bookmark/sync")
@RequiredArgsConstructor
public class BookmarkSyncController {
    private final BookmarkSyncService bookmarkSyncService;

    @PostMapping("/merge")
    public Result merge(@Valid @RequestBody BookmarkSyncMergeBody body) {
        return Result.success(bookmarkSyncService.merge(UserContextHolder.get().getUserId(), body));
    }
}
