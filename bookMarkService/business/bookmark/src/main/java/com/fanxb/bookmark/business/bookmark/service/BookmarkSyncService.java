package com.fanxb.bookmark.business.bookmark.service;

import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteConfirmBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteFinalizeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwritePreviewBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncUnpairBody;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncMergeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteConfirmVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteFinalizeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwritePreviewVo;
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
     * 预览首次同步覆盖将删除的条目及跨配置影响，不写数据库和 Chrome
     *
     * @param userId 当前用户
     * @param body 预览请求
     * @return 覆盖预览
     */
    BookmarkSyncOverwritePreviewVo previewOverwrite(int userId, BookmarkSyncOverwritePreviewBody body);

    /**
     * 确认首次同步覆盖；输入快照过期时返回新预览且不写入
     *
     * @param userId 当前用户
     * @param body 确认请求
     * @return 确认结果或刷新后的预览
     */
    BookmarkSyncOverwriteConfirmVo confirmOverwrite(int userId, BookmarkSyncOverwriteConfirmBody body);

    /**
     * 保留应用侧的首次同步在 Chrome 写入完成后登记新增对应关系
     *
     * @param userId 当前用户
     * @param body 完成请求
     * @return 已登记的目录树
     */
    BookmarkSyncOverwriteFinalizeVo finalizeOverwrite(int userId, BookmarkSyncOverwriteFinalizeBody body);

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

    /**
     * 解除当前账号、Chrome 配置文件内的指定目录对；不存在时按幂等成功处理
     *
     * @param userId 当前用户
     * @param body 解除请求
     */
    void unpair(int userId, BookmarkSyncUnpairBody body);
}
