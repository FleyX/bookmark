package com.fanxb.bookmark.business.bookmark.entity.vo;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

/**
 * 书签编辑后返回给客户端的即时更新数据
 *
 * @author fanxb
 */
@Data
@NoArgsConstructor
@AllArgsConstructor
public class BookmarkUpdateVo {
    private Integer bookmarkId;
    private String name;
    private String url;
    private String icon;
    private String searchKey;
}
