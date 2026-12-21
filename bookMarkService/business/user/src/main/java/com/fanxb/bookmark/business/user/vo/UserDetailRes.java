package com.fanxb.bookmark.business.user.vo;

import lombok.Data;

/**
 * 类功能简述：用户详情响应，含书签数和管理员身份
 *
 * @author fanxb
 */
@Data
public class UserDetailRes {

    private Integer userId;

    private String username;

    private String email;

    private String icon;

    private Long createTime;

    private Long lastLoginTime;

    /**
     * 1正常 0禁用
     */
    private Integer status;

    /**
     * 书签数量，不含文件夹
     */
    private long bookmarkCount;

    /**
     * 是否管理员
     */
    private Boolean isAdmin;
}
