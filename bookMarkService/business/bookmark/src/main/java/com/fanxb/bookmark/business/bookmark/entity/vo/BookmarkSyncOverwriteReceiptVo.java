package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

/**
 * 首次同步覆盖操作重放凭据
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncOverwriteReceiptVo {
    private String confirmationId;
    private String finalizeOperationId;
    private String pairId;
    private String direction;
    private String fingerprint;
    private String chromeTreeHash;
    private String revision;
    private int deletedCount;
    private List<BookmarkSyncAffectedProfileVo> affectedProfiles;
    private List<BookmarkSyncNodeVo> tree;
    private Long acceptedAt;
}
