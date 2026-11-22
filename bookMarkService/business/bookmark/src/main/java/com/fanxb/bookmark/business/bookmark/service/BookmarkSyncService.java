package com.fanxb.bookmark.business.bookmark.service;

import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncMergeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncApplyVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncStateVo;

/**
 * Chrome 书签同步服务
 *
 * @author fanxb
 */
public interface BookmarkSyncService {
    /**
     * 合并 Chrome 与应用目录子树，并返回应用侧树投影
     *
     * @param userId 当前用户
     * @param body 合并请求
     * @return 合并结果
     */
    BookmarkSyncMergeVo merge(int userId, BookmarkSyncMergeBody body);

    /**
     * 读取目录对当前应用侧子树和修订号
     *
     * @param userId 当前用户
     * @param pairId 配对 id
     * @param profileUuid Chrome 配置文件 id
     * @return 应用侧状态
     */
    BookmarkSyncStateVo getState(int userId, String pairId, String profileUuid);

    /**
     * 读取目录对当前应用侧子树，并查询指定操作是否已提交
     *
     * @param userId 当前用户
     * @param pairId 配对 id
     * @param profileUuid Chrome 配置文件 id
     * @param operationId 待确认的操作 id
     * @return 当前应用侧状态及已提交操作快照
     */
    BookmarkSyncStateVo getState(int userId, String pairId, String profileUuid, String operationId);

    /**
     * 以读取时修订号为前置条件应用完整子树
     *
     * @param userId 当前用户
     * @param body 应用请求
     * @return 应用后的状态
     */
    BookmarkSyncApplyVo apply(int userId, BookmarkSyncApplyBody body);
}
