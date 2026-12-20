package com.fanxb.bookmark.business.user.vo;

import com.fanxb.bookmark.business.user.constant.ValidatedConstant;
import lombok.Data;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;

/**
 * 类功能简述：修改密码表单
 * 类功能详述：
 *
 * @author fanxb
 * @date 2019/9/20 16:13
 */
@Data
public class UpdatePasswordBody {

    private String oldPassword;
    @NotBlank(message = "不能为空")
    @Pattern(regexp = ValidatedConstant.PASSWORD_REG, message = ValidatedConstant.PASSWORD_MESSAGE)
    private String password;
}
