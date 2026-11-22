package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import lombok.Data;

import java.util.List;

/**
 * 保留应用侧首次同步的 Chrome 写入完成请求
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncOverwriteFinalizeBody {
    private static final String UUID_PATTERN = "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$";

    @NotBlank(message = "配对 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "配对 id 格式不正确")
    private String pairId;

    @NotBlank(message = "Chrome 配置文件 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "Chrome 配置文件 id 格式不正确")
    private String profileUuid;

    @NotBlank(message = "确认操作 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "确认操作 id 格式不正确")
    private String confirmationId;

    @NotBlank(message = "完成操作 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "完成操作 id 格式不正确")
    private String finalizeOperationId;

    @NotNull(message = "同步子树不能为空")
    private List<@Valid BookmarkSyncApplyNodeBody> tree;
}
