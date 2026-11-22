package com.fanxb.bookmark.business.bookmark.dao;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;
import org.springframework.stereotype.Component;

import java.util.List;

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

    /**
     * 锁定同一 Chrome 配置文件内的目录对，串行化配对注册和范围校验
     *
     * @param userId 账号 id
     * @param profileUuid Chrome 配置文件 id
     * @return 当前配置文件内的目录对
     */
    @Select("select * from bookmark_sync_pair where userId = #{userId} and profileUuid = #{profileUuid} "
            + "order by appRootBookmarkId for update")
    List<BookmarkSyncPairPo> selectByProfileForUpdate(@Param("userId") int userId,
            @Param("profileUuid") String profileUuid);

    /**
     * 读取账号的全部目录对，供首次覆盖计算跨配置影响
     *
     * @param userId 账号 id
     * @return 全部目录对
     */
    @Select("select * from bookmark_sync_pair where userId = #{userId} order by profileUuid, appRootBookmarkId")
    List<BookmarkSyncPairPo> selectByUser(@Param("userId") int userId);

    /**
     * 锁定账号的全部目录对，供首次覆盖确认稳定注册表和影响范围
     *
     * @param userId 账号 id
     * @return 全部目录对
     */
    @Select("select * from bookmark_sync_pair where userId = #{userId} "
            + "order by profileUuid, appRootBookmarkId for update")
    List<BookmarkSyncPairPo> selectByUserForUpdate(@Param("userId") int userId);

    /**
     * 记录最近一次已提交的应用侧操作及其响应投影，供丢失响应后的幂等重放
     *
     * @param pairId 配对 id
     * @param operationId 操作 id
     * @param acceptedAt 接受时间
     * @param result 已接受状态的 JSON 投影
     * @param updateTime 更新时间
     * @return 更新行数
     */
    @Update("update bookmark_sync_pair set lastOperationId = #{operationId}, "
            + "lastOperationAcceptedAt = #{acceptedAt}, lastOperationResult = #{result}, updateTime = #{updateTime} "
            + "where pairId = #{pairId}")
    int updateAcceptedOperation(@Param("pairId") String pairId, @Param("operationId") String operationId,
            @Param("acceptedAt") long acceptedAt, @Param("result") String result,
            @Param("updateTime") long updateTime);
}
