package com.fanxb.bookmark.business.bookmark.service;

import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncMergeVo;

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
}
