package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;
import jakarta.validation.constraints.Size;
import lombok.Data;

import java.util.List;

/**
 * 日常同步提交的应用侧期望子树
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncApplyNodeBody {
    @Positive(message = "应用书签 id 必须为正数")
    private Integer appId;

    @Size(max = 255, message = "Chrome 节点 id 不能超过 255 个字符")
    private String chromeId;

    @NotNull(message = "书签标题不能为空")
    private String title;

    /**
     * 为空表示目录
     */
    private String url;

    private List<@Valid BookmarkSyncApplyNodeBody> children;
}
