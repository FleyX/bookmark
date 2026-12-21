package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Positive;
import jakarta.validation.constraints.Size;
import lombok.Data;

/**
 * 解除 Chrome 书签同步目录对请求
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncUnpairBody {
    private static final String UUID_PATTERN = "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$";

    @NotBlank(message = "配对 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "配对 id 格式不正确")
    private String pairId;

    @NotBlank(message = "Chrome 配置文件 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "Chrome 配置文件 id 格式不正确")
    private String profileUuid;

    @NotBlank(message = "Chrome 根目录 id 不能为空")
    @Size(max = 255, message = "Chrome 根目录 id 不能超过 255 个字符")
    private String chromeRootId;

    @NotNull(message = "应用根目录 id 不能为空")
    @Positive(message = "应用根目录 id 必须为正数")
    private Integer appRootBookmarkId;
}
