package com.fanxb.bookmark.common.dao;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.fanxb.bookmark.common.entity.po.User;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.springframework.stereotype.Component;

/**
 * 类功能简述：
 * 类功能详述：
 *
 * @author fanxb
 * @date 2019/7/9 14:47
 */
@Component
public interface CommonUserDao extends BaseMapper<User> {

    /**
     * Description: 实时查询账号是否存在及其是否为启用状态的管理员
     *
     * @param userId 用户id
     * @return null 账号不存在；0 非启用管理员；1 启用管理员
     * @author fanxb
     */
    @Select("select case when isAdmin = 1 and status = 1 then 1 else 0 end from user where userId=#{userId}")
    Integer selectAdminStatusByUserId(@Param("userId") int userId);
}
