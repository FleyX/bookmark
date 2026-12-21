package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

/**
 * 保留应用侧首次同步完成结果
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncOverwriteFinalizeVo {
    private String operationId;
    private String revision;
    private List<BookmarkSyncNodeVo> tree;
    private boolean replayed;
}
