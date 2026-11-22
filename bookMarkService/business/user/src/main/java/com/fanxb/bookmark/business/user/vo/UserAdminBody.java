package com.fanxb.bookmark.business.user.vo;

import jakarta.validation.constraints.NotNull;
import lombok.Data;

/**
 * 类功能简述：授予或撤销管理员身份请求体
 *
 * @author fanxb
 */
@Data
public class UserAdminBody {

    @NotNull(message = "用户id不能为空")
    private Integer userId;

    @NotNull(message = "管理员身份不能为空")
    private Boolean isAdmin;
}
