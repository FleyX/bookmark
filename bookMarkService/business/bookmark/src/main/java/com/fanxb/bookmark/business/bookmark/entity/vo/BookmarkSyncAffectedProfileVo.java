package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

/**
 * 覆盖应用目录时受影响的其他 Chrome 配置目录对
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkSyncAffectedProfileVo {
    private String profileUuid;
    private String pairId;
    private Integer appRootBookmarkId;
}
