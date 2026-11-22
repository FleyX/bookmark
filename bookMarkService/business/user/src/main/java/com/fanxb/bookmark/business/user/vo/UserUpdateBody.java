package com.fanxb.bookmark.business.user.vo;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import lombok.Data;

/**
 * 类功能简述：管理员编辑用户资料表单
 *
 * @author fanxb
 */
@Data
public class UserUpdateBody {

    @NotNull(message = "用户id不能为空")
    private Integer userId;

    @NotBlank(message = "用户名不能为空")
    @Pattern(regexp = "^\\w{1,20}$", message = "用户名为1-20位字母、数字或下划线组合")
    private String username;

    @NotBlank(message = "邮箱不能为空")
    @Email(message = "请输入有效邮箱地址")
    @Size(max = 40, message = "邮箱最多40个字符")
    private String email;
}
