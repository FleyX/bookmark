package com.fanxb.bookmark.business.bookmark.entity.po;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

/**
 * 同步目录对
 *
 * @author fanxb
 */
@Data
@TableName("bookmark_sync_pair")
public class BookmarkSyncPairPo {
    @TableId(type = IdType.AUTO)
    private Long id;
    private String pairId;
    private Integer userId;
    private String profileUuid;
    private String chromeRootId;
    private Integer appRootBookmarkId;
    private String lastOperationId;
    private Long lastOperationAcceptedAt;
    private String lastOperationResult;
    private Long createTime;
    private Long updateTime;
}
