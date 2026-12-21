package com.fanxb.bookmark.business.bookmark.entity.po;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

/**
 * 同步目录对内的条目对应关系
 *
 * @author fanxb
 */
@Data
@TableName("bookmark_sync_item")
public class BookmarkSyncItemPo {
    @TableId(type = IdType.AUTO)
    private Long id;
    private String pairId;
    private Integer appBookmarkId;
    private String chromeId;
    private Long createTime;
}
