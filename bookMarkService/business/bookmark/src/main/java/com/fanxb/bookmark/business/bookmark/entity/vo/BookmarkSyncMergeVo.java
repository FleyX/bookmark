package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;

import java.util.List;

/**
 * 首次同步合并结果
 *
 * @author fanxb
 */
@Data
@AllArgsConstructor
public class BookmarkSyncMergeVo {
    private String pairId;
    private List<BookmarkSyncNodeVo> tree;
}
