package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import lombok.Data;

import java.util.List;

/**
 * Chrome 同步子树节点
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncNodeBody {
    @NotBlank(message = "Chrome 节点 id 不能为空")
    @Size(max = 255, message = "Chrome 节点 id 不能超过 255 个字符")
    private String id;

    @NotNull(message = "Chrome 节点标题不能为空")
    private String title;

    /**
     * 为空表示目录
     */
    private String url;

    private List<BookmarkSyncNodeBody> children;
}
