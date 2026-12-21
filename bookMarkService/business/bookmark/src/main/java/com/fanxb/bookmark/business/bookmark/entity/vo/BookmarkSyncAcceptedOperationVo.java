package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

/**
 * 已提交的应用侧同步操作快照
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncAcceptedOperationVo {
    private String operationId;
    private String revision;
    private List<BookmarkSyncNodeVo> tree;
    private Long acceptedAt;
}
