package com.fanxb.bookmark.business.bookmark.service;

import java.util.List;
import java.util.Map;
import java.util.Set;

import org.springframework.web.multipart.MultipartFile;

import com.fanxb.bookmark.business.bookmark.entity.MoveNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSnapshotVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkUpdateVo;
import com.fanxb.bookmark.common.entity.po.Bookmark;

/**
 * Created with IntelliJ IDEA
 *
 * @author fanxb
 *         Date: 2020/3/29
 *         Time: 12:25
 */
public interface BookmarkService {
    /**
     * chrome导出书签tag
     */
    String DT = "dt";
    String A = "a";

    /**
     * Description: 根据userId和path获取书签列表
     *
     * @param userId userId
     * @param path   path
     * @return java.util.List<com.fanxb.bookmark.common.entity.po.Bookmark>
     * @author fanxb
     * @date 2019/7/15 13:40
     */
    List<Bookmark> getBookmarkListByPath(int userId, String path);

    /**
     * 功能描述: 获取某个用户的书签map
     *
     * @param userId userId
     * @return java.util.Map<java.lang.String, java.util.List <
     *         com.fanxb.bookmark.common.entity.po.Bookmark>>
     * @author fanxb
     * @date 2019/12/14 0:02
     */
    Map<String, List<Bookmark>> getOneBookmarkTree(int userId);

    /**
     * 获取用户书签数据和对应版本的一致快照
     *
     * @param userId 用户id
     * @return 书签快照
     */
    BookmarkSnapshotVo getCurrentUserSnapshot(int userId);

    /**
     * Description: 解析书签文件
     *
     * @param stream 输入流
     * @param path   存放路径
     * @param userId userId
     * @throws Exception 各种异常
     * @author fanxb
     * @date 2019/7/9 18:44
     */
    void parseBookmarkFile(int userId, MultipartFile file, String path) throws Exception;

    /**
     * Description: 详情
     *
     * @param bookmark 插入一条记录
     * @return com.fanxb.bookmark.common.entity.po.Bookmark
     * @author fanxb
     * @date 2019/7/12 17:18
     */
    Bookmark addOne(Bookmark bookmark);

    /**
     * Description: 编辑某个用户的某个书签
     *
     * @param userId   userId
     * @param bookmark bookmark
     * @return 更新后的书签即时数据
     * @author fanxb
     * @date 2019/7/17 14:42
     */
    BookmarkUpdateVo updateOne(int userId, Bookmark bookmark);

    /**
     * Description: 批量删除书签
     *
     * @param userId         用户id
     * @param pathList       要删除的路径list
     * @param bookmarkIdList 书签id list
     * @author fanxb
     * @date 2019/7/12 14:09
     */
    void batchDelete(int userId, List<String> pathList, List<Integer> bookmarkIdList);

    /**
     * 功能描述: 移动一个节点
     *
     * @param userId userId
     * @param body   body
     * @author 123
     * @date 2020/3/29 12:30
     */
    void moveNode(int userId, MoveNodeBody body);

    /**
     * 功能描述: 当前用户书签访问次数+1
     *
     * @param id 书签id
     * @author fanxb
     * @date 2020/5/12 10:21
     */
    void visitNumPlus(int id);

    /**
     * 功能描述: 获取用户访问次数前num的书签数据
     *
     * @param num 获取条数
     * @return java.util.List<com.fanxb.bookmark.common.entity.po.Bookmark>
     * @author fanxb
     * @date 2020/8/26 15:54
     */
    List<Bookmark> userPopular(int num);

    /**
     * 更新某个用户的icon数据
     *
     * @param userId 用户id
     * @author fanxb
     * @date 2021/3/11
     **/
    void updateUserBookmarkIcon(int userId);

    /***
     * 检查无父节点的数据
     * 
     * @author fanxb
     * @param delete 是否删除数据
     * @param userId 用户id
     * @return java.util.List<java.lang.String>
     * @date 2021/3/17
     **/
    Set<String> dealBadBookmark(boolean delete, int userId);

    /**
     * 统计某个用户的书签数量（不含文件夹）
     *
     * @param userId 用户id
     * @return long
     * @author fanxb
     */
    long countBookmarkByUserId(int userId);
}
