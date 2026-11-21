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
     * Description: 实时查询用户当前是否为启用状态的管理员
     *
     * @param userId 用户id
     * @return int 匹配记录数
     * @author fanxb
     */
    @Select("select count(1) from user where userId=#{userId} and isAdmin=1 and status=1")
    int countEnabledAdmin(@Param("userId") int userId);
}
