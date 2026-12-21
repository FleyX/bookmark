package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

/**
 * 首次同步覆盖预览
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncOverwritePreviewVo {
    private String pairId;
    private String direction;
    private String fingerprint;
    private String appRevision;
    private int deletedCount;
    private List<BookmarkSyncAffectedProfileVo> affectedProfiles;
    private List<BookmarkSyncNodeVo> tree;
}
