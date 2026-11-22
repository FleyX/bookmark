package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;

import java.util.List;

/**
 * Chrome 日常同步应用侧状态
 *
 * @author fanxb
 */
@Data
@AllArgsConstructor
public class BookmarkSyncStateVo {
    private String pairId;
    private String revision;
    private List<BookmarkSyncNodeVo> tree;
}
