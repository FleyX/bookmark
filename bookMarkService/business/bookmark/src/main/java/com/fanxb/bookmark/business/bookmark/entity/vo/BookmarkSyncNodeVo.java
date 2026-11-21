package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.Data;

import java.util.List;

/**
 * 应用侧同步树投影
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncNodeVo {
    private Integer appId;
    private String chromeId;
    private String title;
    private String url;
    private List<BookmarkSyncNodeVo> children;
}
