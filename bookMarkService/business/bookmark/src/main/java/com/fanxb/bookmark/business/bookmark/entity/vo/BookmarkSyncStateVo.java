package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

/**
 * Chrome 日常同步应用侧状态
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncStateVo {
    private String pairId;
    private String revision;
    private String appRevision;
    private List<BookmarkSyncNodeVo> tree;
    private BookmarkSyncAcceptedOperationVo acceptedOperation;

    public BookmarkSyncStateVo(String pairId, String revision, List<BookmarkSyncNodeVo> tree) {
        this(pairId, revision, null, tree, null);
    }
}
