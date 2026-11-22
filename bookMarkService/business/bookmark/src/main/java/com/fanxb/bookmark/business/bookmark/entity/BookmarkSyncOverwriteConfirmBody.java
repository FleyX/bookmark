package com.fanxb.bookmark.business.bookmark.entity;

import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Positive;
import jakarta.validation.constraints.Size;
import lombok.Data;

import java.util.List;

/**
 * 首次同步覆盖确认请求
 *
 * @author fanxb
 */
@Data
public class BookmarkSyncOverwriteConfirmBody {
    private static final String UUID_PATTERN = "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$";

    @NotBlank(message = "配对 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "配对 id 格式不正确")
    private String pairId;

    /**
     * 缺失目录恢复时可替换的旧配对 id；只用于本次预览/确认排除旧配对的范围校验。
     */
    @Pattern(regexp = UUID_PATTERN, message = "待替换配对 id 格式不正确")
    private String replacementPairId;

    @NotBlank(message = "Chrome 配置文件 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "Chrome 配置文件 id 格式不正确")
    private String profileUuid;

    @NotBlank(message = "Chrome 根目录 id 不能为空")
    @Size(max = 255, message = "Chrome 根目录 id 不能超过 255 个字符")
    private String chromeRootId;

    @NotNull(message = "Chrome 根目录标题不能为空")
    @Size(max = 2000, message = "Chrome 根目录标题不能超过 2000 个字符")
    private String chromeRootTitle;

    @NotNull(message = "Chrome 根目录位置不能为空")
    @Size(max = 255, message = "Chrome 根目录位置不能超过 255 个字符")
    private String chromeRootParentId;

    @NotNull(message = "应用根目录 id 不能为空")
    @Positive(message = "应用根目录 id 必须为正数")
    private Integer appRootBookmarkId;

    @NotBlank(message = "覆盖方向不能为空")
    @Pattern(regexp = "^(KEEP_APP|KEEP_BROWSER)$", message = "覆盖方向不正确")
    private String direction;

    @NotBlank(message = "预览指纹不能为空")
    @Pattern(regexp = "^[0-9a-f]{64}$", message = "预览指纹格式不正确")
    private String fingerprint;

    @NotBlank(message = "确认操作 id 不能为空")
    @Pattern(regexp = UUID_PATTERN, message = "确认操作 id 格式不正确")
    private String operationId;

    private boolean receiptOnly;

    @NotNull(message = "Chrome 子树不能为空")
    private List<@Valid BookmarkSyncNodeBody> chromeTree;
}
