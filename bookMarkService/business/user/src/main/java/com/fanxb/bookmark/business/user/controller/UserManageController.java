package com.fanxb.bookmark.business.user.controller;

import com.fanxb.bookmark.business.user.service.UserManageService;
import com.fanxb.bookmark.business.user.vo.UserAdminBody;
import com.fanxb.bookmark.business.user.vo.UserCreateBody;
import com.fanxb.bookmark.business.user.vo.UserResetPasswordBody;
import com.fanxb.bookmark.business.user.vo.UserStatusBody;
import com.fanxb.bookmark.business.user.vo.UserUpdateBody;
import com.fanxb.bookmark.common.entity.Result;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 类功能简述：用户管理接口
 * 类功能详述：管理员鉴权由 LoginFilter 统一完成，URL 登记见 web 模块 permissions.yml 的 admin 段
 *
 * @author fanxb
 */
@RestController
@RequestMapping("/user/manage")
@RequiredArgsConstructor
public class UserManageController {

    private final UserManageService userManageService;

    /**
     * Description: 用户分页列表
     *
     * @param pageNum  页码，从1开始
     * @param pageSize 页大小
     * @param keyword  关键字，模糊匹配 username/email，可为空
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @GetMapping("/page")
    public Result page(int pageNum, int pageSize, String keyword) {
        return Result.success(userManageService.page(pageNum, pageSize, keyword));
    }

    /**
     * Description: 用户详情，含书签数和管理员身份
     *
     * @param userId 用户id
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @GetMapping("/detail")
    public Result detail(int userId) {
        return Result.success(userManageService.detail(userId));
    }

    /**
     * Description: 管理员新增普通用户
     *
     * @param body 新增用户表单
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @PutMapping
    public Result create(@Valid @RequestBody UserCreateBody body) {
        userManageService.create(body);
        return Result.success();
    }

    /**
     * Description: 管理员编辑用户用户名和邮箱
     *
     * @param body 编辑用户表单
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @PostMapping
    public Result updateProfile(@Valid @RequestBody UserUpdateBody body) {
        userManageService.updateProfile(body);
        return Result.success();
    }

    /**
     * Description: 启用/禁用用户
     *
     * @param body 表单
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @PostMapping("/status")
    public Result updateStatus(@Valid @RequestBody UserStatusBody body) {
        userManageService.updateStatus(body.getUserId(), body.getStatus());
        return Result.success();
    }

    /**
     * Description: 授予或撤销管理员身份
     *
     * @param body 表单
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @PostMapping("/admin")
    public Result updateAdmin(@Valid @RequestBody UserAdminBody body) {
        userManageService.updateAdmin(body.getUserId(), body.getIsAdmin());
        return Result.success();
    }

    /**
     * Description: 重置用户密码
     *
     * @param body 表单
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @PostMapping("/resetPassword")
    public Result resetPassword(@Valid @RequestBody UserResetPasswordBody body) {
        userManageService.resetPassword(body.getUserId(), body.getPassword());
        return Result.success();
    }

    /**
     * Description: 永久删除用户及其个人数据
     *
     * @param userId 用户id
     * @return com.fanxb.bookmark.common.entity.Result
     * @author fanxb
     */
    @DeleteMapping
    public Result delete(int userId) {
        userManageService.delete(userId);
        return Result.success();
    }
}
