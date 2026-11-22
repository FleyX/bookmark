package com.fanxb.bookmark.business.user.service;

import com.fanxb.bookmark.business.user.vo.UserCreateBody;
import com.fanxb.bookmark.business.user.vo.UserDetailRes;
import com.fanxb.bookmark.business.user.vo.UserPageRes;
import com.fanxb.bookmark.business.user.vo.UserUpdateBody;

/**
 * 类功能简述：用户管理服务
 *
 * @author fanxb
 */
public interface UserManageService {

    /**
     * Description: 分页查询用户，keyword 模糊匹配 username/email
     *
     * @param pageNum  页码，从1开始
     * @param pageSize 页大小
     * @param keyword  关键字，可为空
     * @return com.fanxb.bookmark.business.user.vo.UserPageRes
     * @author fanxb
     */
    UserPageRes page(int pageNum, int pageSize, String keyword);

    /**
     * Description: 用户详情，含书签数和管理员身份
     *
     * @param userId 用户id
     * @return com.fanxb.bookmark.business.user.vo.UserDetailRes
     * @author fanxb
     */
    UserDetailRes detail(int userId);

    /**
     * Description: 管理员创建普通用户并初始化个人搜索引擎
     *
     * @param body 新增用户表单
     * @author fanxb
     */
    void create(UserCreateBody body);

    /**
     * Description: 管理员编辑用户用户名和邮箱
     *
     * @param body 编辑用户表单
     * @author fanxb
     */
    void updateProfile(UserUpdateBody body);

    /**
     * Description: 启用/禁用用户，禁用后旧 JWT 失效
     *
     * @param userId 用户id
     * @param status 1正常 0禁用
     * @author fanxb
     */
    void updateStatus(int userId, int status);

    /**
     * Description: 授予或撤销管理员身份
     *
     * @param userId  用户id
     * @param isAdmin 是否管理员
     * @author fanxb
     */
    void updateAdmin(int userId, boolean isAdmin);

    /**
     * Description: 重置用户密码，重置后旧 JWT 失效
     *
     * @param userId   用户id
     * @param password 新密码明文
     * @author fanxb
     */
    void resetPassword(int userId, String password);

    /**
     * Description: 永久删除用户，由数据库级联清理个人数据并解除反馈关联
     *
     * @param userId 用户id
     * @author fanxb
     */
    void delete(int userId);
}
