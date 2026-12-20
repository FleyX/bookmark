package com.fanxb.bookmark.business.bookmark.dao;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.fanxb.bookmark.business.bookmark.entity.po.PInBookmarkPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.HomePinItemVo;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

import java.util.List;

/**
 * @author fanxb
 */
@Mapper
public interface PinBookmarkDao extends BaseMapper<PInBookmarkPo> {

    /***
     * 获取用户固定的书签
     *
     * @param userId userId
     *  @return {@link List<HomePinItemVo>}
     * @author fanxb
     */
    @Select("select a.id,b.bookmarkId,b.name,b.url,b.icon from pin_bookmark a inner join bookmark b "
            + "on a.bookmarkId=b.bookmarkId and a.userId=b.userId where a.userId=#{userId} and b.type=0 order by a.sort, a.id")
    List<HomePinItemVo> selectUserPin(@Param("userId") int userId);

    /** 按用户串行检查 Pin 数量和分配排序。 */
    @Select("select userId from user where userId=#{userId} for update")
    Integer lockOwner(@Param("userId") int userId);

    @Delete("delete from pin_bookmark where id=#{id} and userId=#{userId}")
    void deleteOwned(@Param("userId") int userId, @Param("id") int id);

    /**
     * 获取当前最大的序列号
     *
     * @param userId userId
     * @return {@link int}
     * @author fanxb
     */
    @Select("select ifnull(max(sort),0) from pin_bookmark where userId=#{userId}")
    int getUserMaxSort(int userId);

    /**
     * 删除书签后，需要清理此表,将不存在的书签删除
     *
     * @param userId userId
     * @author fanxb
     */
    void deleteUnExistBookmark(int userId);
}
