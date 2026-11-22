package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import lombok.Data;

import java.util.List;

/**
 * 日常同步应用请求
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncApplyBody {
    private static final String UUID_PATTERN = "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$";

    @NotBlank(message = "配对 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "配对 id 格式不正确")
    private String pairId;

    @NotBlank(message = "Chrome 配置文件 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "Chrome 配置文件 id 格式不正确")
    private String profileUuid;

    @NotBlank(message = "应用侧修订号不能为空")
    @Size(max = 64, message = "应用侧修订号格式不正确")
    private String revision;

    @NotBlank(message = "同步操作 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "同步操作 id 格式不正确")
    private String operationId;

    @NotNull(message = "同步子树不能为空")
    private List<@Valid BookmarkSyncApplyNodeBody> tree;

    /**
     * 01 版本已复制但可能尚未落库的 Chrome 条目对应关系
     */
    private List<@Valid BookmarkSyncCopyBody> copyAssociations;
}
