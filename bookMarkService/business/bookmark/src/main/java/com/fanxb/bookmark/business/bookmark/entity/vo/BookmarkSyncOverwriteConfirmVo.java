package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

/**
 * 首次同步覆盖确认结果
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncOverwriteConfirmVo {
    private boolean stale;
    private boolean replayed;
    private BookmarkSyncOverwritePreviewVo preview;
    private String pairId;
    private String operationId;
    private String revision;
    private List<BookmarkSyncNodeVo> tree;

    public static BookmarkSyncOverwriteConfirmVo stale(BookmarkSyncOverwritePreviewVo preview) {
        return new BookmarkSyncOverwriteConfirmVo(true, false, preview, null, null, null, null);
    }

    public static BookmarkSyncOverwriteConfirmVo accepted(String pairId, String operationId, String revision,
            List<BookmarkSyncNodeVo> tree, boolean replayed) {
        return new BookmarkSyncOverwriteConfirmVo(false, replayed, null, pairId, operationId, revision, tree);
    }
}
