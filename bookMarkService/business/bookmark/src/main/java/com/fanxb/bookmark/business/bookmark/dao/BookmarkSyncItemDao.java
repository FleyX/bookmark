package com.fanxb.bookmark.business.bookmark.dao;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncItemPo;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.springframework.stereotype.Component;

import java.util.List;

/**
 * 同步条目对应关系数据访问
 *
 * @author fanxb
 */
@Component
public interface BookmarkSyncItemDao extends BaseMapper<BookmarkSyncItemPo> {
    @Select("select * from bookmark_sync_item where pairId = #{pairId}")
    List<BookmarkSyncItemPo> selectByPairId(@Param("pairId") String pairId);

    @Select("select * from bookmark_sync_item where pairId = #{pairId} for update")
    List<BookmarkSyncItemPo> selectByPairIdForUpdate(@Param("pairId") String pairId);
}
