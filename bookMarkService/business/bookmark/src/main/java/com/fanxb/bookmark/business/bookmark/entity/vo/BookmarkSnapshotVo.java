package com.fanxb.bookmark.business.bookmark.entity.vo;

import com.fanxb.bookmark.common.entity.po.Bookmark;
import lombok.AllArgsConstructor;
import lombok.Data;

import java.util.List;
import java.util.Map;

/**
 * 当前用户书签快照
 *
 * @author fanxb
 */
@Data
@AllArgsConstructor
public class BookmarkSnapshotVo {
    private int userId;
    private int version;
    private Map<String, List<Bookmark>> treeData;
}
