package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;

import java.util.List;

/**
 * 应用侧同步写入结果
 *
 * @author fanxb
 */
@Data
@AllArgsConstructor
public class BookmarkSyncApplyVo {
    private String operationId;
    private String revision;
    private List<BookmarkSyncNodeVo> tree;
    private boolean replayed;
}
