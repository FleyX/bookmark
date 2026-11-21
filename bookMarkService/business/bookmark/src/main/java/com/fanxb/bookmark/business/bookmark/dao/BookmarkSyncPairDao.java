package com.fanxb.bookmark.business.bookmark.dao;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.springframework.stereotype.Component;

/**
 * 同步目录对数据访问
 *
 * @author fanxb
 */
@Component
public interface BookmarkSyncPairDao extends BaseMapper<BookmarkSyncPairPo> {
    @Select("select * from bookmark_sync_pair where pairId = #{pairId}")
    BookmarkSyncPairPo selectByPairId(@Param("pairId") String pairId);

    @Select("select * from bookmark_sync_pair where userId = #{userId} and profileUuid = #{profileUuid} "
            + "and chromeRootId = #{chromeRootId}")
    BookmarkSyncPairPo selectByChromeRoot(@Param("userId") int userId, @Param("profileUuid") String profileUuid,
            @Param("chromeRootId") String chromeRootId);

    @Select("select * from bookmark_sync_pair where userId = #{userId} and profileUuid = #{profileUuid} "
            + "and appRootBookmarkId = #{appRootBookmarkId}")
    BookmarkSyncPairPo selectByAppRoot(@Param("userId") int userId, @Param("profileUuid") String profileUuid,
            @Param("appRootBookmarkId") int appRootBookmarkId);
}
