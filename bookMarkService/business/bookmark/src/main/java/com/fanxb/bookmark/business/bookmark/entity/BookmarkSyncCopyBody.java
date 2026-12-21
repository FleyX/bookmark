package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;
import jakarta.validation.constraints.Size;
import lombok.Data;

/**
 * 插件已创建但可能尚未落库的 Chrome 条目对应关系
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncCopyBody {
    @NotNull(message = "应用书签 id 不能为空")
    @Positive(message = "应用书签 id 必须为正数")
    private Integer appBookmarkId;

    @NotBlank(message = "Chrome 节点 id 不能为空")
    @Size(max = 255, message = "Chrome 节点 id 不能超过 255 个字符")
    private String chromeId;

    @NotBlank(message = "Chrome 父目录 id 不能为空")
    @Size(max = 255, message = "Chrome 父目录 id 不能超过 255 个字符")
    private String chromeParentId;
}
