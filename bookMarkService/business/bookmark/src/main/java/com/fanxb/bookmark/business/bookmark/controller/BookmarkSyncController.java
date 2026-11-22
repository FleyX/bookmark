package com.fanxb.bookmark.business.bookmark.controller;

import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteConfirmBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteFinalizeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwritePreviewBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncUnpairBody;
import com.fanxb.bookmark.business.bookmark.service.BookmarkSyncService;
import com.fanxb.bookmark.common.entity.Result;
import com.fanxb.bookmark.common.util.UserContextHolder;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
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

    @PostMapping("/overwrite/preview")
    public Result previewOverwrite(@Valid @RequestBody BookmarkSyncOverwritePreviewBody body) {
        return Result.success(bookmarkSyncService.previewOverwrite(UserContextHolder.get().getUserId(), body));
    }

    @PostMapping("/overwrite/confirm")
    public Result confirmOverwrite(@Valid @RequestBody BookmarkSyncOverwriteConfirmBody body) {
        return Result.success(bookmarkSyncService.confirmOverwrite(UserContextHolder.get().getUserId(), body));
    }

    @PostMapping("/overwrite/finalize")
    public Result finalizeOverwrite(@Valid @RequestBody BookmarkSyncOverwriteFinalizeBody body) {
        return Result.success(bookmarkSyncService.finalizeOverwrite(UserContextHolder.get().getUserId(), body));
    }

    @GetMapping("/state")
    public Result getState(String pairId, String profileUuid, String operationId) {
        return Result.success(bookmarkSyncService.getState(UserContextHolder.get().getUserId(), pairId, profileUuid,
                operationId));
    }

    @PostMapping("/apply")
    public Result apply(@Valid @RequestBody BookmarkSyncApplyBody body) {
        return Result.success(bookmarkSyncService.apply(UserContextHolder.get().getUserId(), body));
    }

    @DeleteMapping("/unpair")
    public Result unpair(@Valid @RequestBody BookmarkSyncUnpairBody body) {
        bookmarkSyncService.unpair(UserContextHolder.get().getUserId(), body);
        return Result.success();
    }
}
