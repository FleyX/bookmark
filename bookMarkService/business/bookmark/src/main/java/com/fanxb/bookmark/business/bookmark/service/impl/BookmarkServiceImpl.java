package com.fanxb.bookmark.business.bookmark.service.impl;

import java.io.File;
import java.net.SocketTimeoutException;
import java.net.URL;
import java.nio.file.Paths;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.stream.Collectors;

import com.fanxb.bookmark.common.util.*;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Isolation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.web.multipart.MultipartFile;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.constant.FileConstant;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.HostIconDao;
import com.fanxb.bookmark.business.bookmark.entity.MoveNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSnapshotVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkUpdateVo;
import com.fanxb.bookmark.business.bookmark.entity.redis.BookmarkDeleteMessage;
import com.fanxb.bookmark.business.bookmark.entity.redis.VisitNumPlus;
import com.fanxb.bookmark.business.bookmark.service.BookmarkService;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.constant.RedisConstant;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;

import cn.hutool.core.codec.Base64Decoder;
import cn.hutool.core.io.FileUtil;
import cn.hutool.core.util.IdUtil;
import cn.hutool.core.util.ObjectUtil;
import cn.hutool.core.util.StrUtil;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import okhttp3.Request;
import okhttp3.Response;

/**
 * 类功能简述：
 * 类功能详述：
 *
 * @author fanxb
 */
@Service
@Slf4j
@RequiredArgsConstructor
public class BookmarkServiceImpl implements BookmarkService {
    @Value("${urlIconAddress}")
    private String urlIconAddress;

    private final BookmarkDao bookmarkDao;
    private final PinYinService pinYinService;
    private final UserApi userApi;
    private final HostIconDao hostIconDao;
    

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void parseBookmarkFile(int userId, MultipartFile file, String path) throws Exception {
        if (file.isEmpty()) {
            throw new CustomException("书签文件为空");
        }
        boolean oneEnv = StrUtil.endWithIgnoreCase(file.getOriginalFilename(), ".db3");
        List<Bookmark> nodes = oneEnv ? new ArrayList<>() : new BookmarkHtmlReader().read(userId, file.getBytes());
        if (!"".equals(path)) {
            requireFolderPath(userId, path);
        }
        // 在查询已有节点前锁定本用户的版本行，避免两个标签页同时导入产生额外副本。失败时随事务回滚。
        userApi.versionPlus(userId);
        if (oneEnv) {
            int sort = ObjectUtil.defaultIfNull(bookmarkDao.selectMaxSort(userId, path), 0) + 1;
            readFromOneEnv(nodes, userId, file, path, sort);
            for (int i = 0; i < nodes.size(); i += 1000) {
                bookmarkDao.updateSearchKeyBatch(pinYinService.changeBookmarks(nodes.subList(i, Math.min(nodes.size(), i + 1000))));
            }
        } else {
            List<Bookmark> links = new ArrayList<>();
            importBookmarks(userId, path, nodes, true, links);
            for (int i = 0; i < links.size(); i += 500) {
                bookmarkDao.insertImportedLinks(pinYinService.changeBookmarks(links.subList(i, Math.min(links.size(), i + 500))));
            }
            if (links.isEmpty()) {
                return;
            }
        }
        // 事务提交后才能查到新导入的书签。
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override
            public void afterCommit() {
                ThreadPoolUtil.execute(() -> updateUserBookmarkIcon(userId));
            }
        });
    }

    private record ImportKey(int type, String name, String url) {
        ImportKey(Bookmark item) {
            this(item.getType(), item.getName(), item.getUrl());
        }
    }

    private void importBookmarks(int userId, String path, List<Bookmark> nodes, boolean existingFolder, List<Bookmark> links) {
        if (path.length() > 500) {
            throw new CustomException("书签目录层级过深");
        }
        // 只消费导入前已有的同层节点，每个最多匹配一次，保留源文件里合法的重复书签和同名目录。
        Map<ImportKey, ArrayDeque<Bookmark>> existing = new HashMap<>();
        int sort = 0;
        if (existingFolder) {
            for (Bookmark item : bookmarkDao.getListByUserIdAndPath(userId, path)) {
                existing.computeIfAbsent(new ImportKey(item), k -> new ArrayDeque<>()).add(item);
                sort = Math.max(sort, item.getSort());
            }
        }
        for (Bookmark node : nodes) {
            ArrayDeque<Bookmark> matches = existing.get(new ImportKey(node));
            Bookmark match = matches == null ? null : matches.poll();
            if (match == null) {
                node.setPath(path);
                node.setSort(++sort);
                if (node.getType() == Bookmark.BOOKMARK_TYPE) {
                    links.add(node);
                } else {
                    bookmarkDao.insertOne(pinYinService.changeBookmark(node));
                }
            }
            if (node.getType() == Bookmark.FOLDER_TYPE) {
                int folderId = match == null ? node.getBookmarkId() : match.getBookmarkId();
                importBookmarks(userId, path + "." + folderId, node.getChildren(), match != null, links);
            }
        }
    }

    /**
     * 处理oneenv的导出
     *
     * @param bookmarks 书签列表
     * @param userId    用户id
     * @param file      file
     * @param path      path
     * @param sort      sort
     */
    private void readFromOneEnv(List<Bookmark> bookmarks, int userId, MultipartFile file, String path, int sort) {
        String filePath = CommonConstant.fileSavePath + "/files/" + IdUtil.simpleUUID() + ".db3";
        try {
            file.transferTo(FileUtil.newFile(filePath));
            try (Connection conn = DriverManager.getConnection("jdbc:sqlite:" + filePath)) {
                Statement stat = conn.createStatement();
                ResultSet rs = stat.executeQuery("select * from on_categorys");
                Map<Long, Bookmark> folderMap = new HashMap<>();
                Map<Long, Integer> childSortBaseMap = new HashMap<>();
                while (rs.next()) {
                    long addTime = rs.getLong("add_time");
                    Bookmark folder = new Bookmark(userId, path, StrUtil.nullToEmpty(rs.getString("name")), addTime == 0 ? System.currentTimeMillis() : addTime * 1000, sort++);
                    int childSortBase = 0;
                    if (insertOne(folder)) {
                        childSortBase = ObjectUtil.defaultIfNull(bookmarkDao.selectMaxSort(userId, path), 0);
                    }
                    long id = rs.getLong("id");
                    folderMap.put(id, folder);
                    childSortBaseMap.put(id, childSortBase);
                }
                rs.close();
                rs = stat.executeQuery("select * from on_links");
                while (rs.next()) {
                    long fId = rs.getLong("fid");
                    long addTime = rs.getLong("add_time");
                    int tempSort = childSortBaseMap.get(fId);
                    childSortBaseMap.put(fId, tempSort + 1);
                    Bookmark folder = folderMap.get(fId);
                    String curPath = folder == null ? "" : folder.getPath() + "." + folder.getBookmarkId();
                    Bookmark bookmark = new Bookmark(userId, curPath, StrUtil.nullToEmpty(rs.getString("title"))
                            , StrUtil.nullToEmpty(rs.getString("url")), "", addTime == 0 ? System.currentTimeMillis() : addTime * 1000, tempSort);
                    bookmarks.add(bookmark);
                    insertOne(bookmark);
                }
                rs.close();
                stat.close();
            }
        } catch (Exception e) {
            throw new RuntimeException(e);
        }
    }

    /**
     * Description: 插入一条书签，如果已经存在同名书签将跳过
     *
     * @param node node
     * @return boolean 如果已经存在返回true，否则false
     * @author fanxb
     */
    private boolean insertOne(Bookmark node) {
        //先根据name,userId,parentId获取此节点id
        Integer id = bookmarkDao.selectIdByUserIdAndNameAndPath(node.getUserId(), node.getName(), node.getPath());
        if (id == null) {
            bookmarkDao.insertOne(node);
            return false;
        } else {
            node.setBookmarkId(id);
            return true;
        }
    }


    @Override
    public Map<String, List<Bookmark>> getOneBookmarkTree(int userId) {
        List<Bookmark> list = bookmarkDao.getListByUserId(userId);
        Map<String, List<Bookmark>> map = new HashMap<>(50);
        list.forEach(item -> {
            map.computeIfAbsent(item.getPath(), k -> new ArrayList<>());
            map.get(item.getPath()).add(item);
        });
        return map;
    }

    @Override
    @Transactional(readOnly = true, isolation = Isolation.REPEATABLE_READ)
    public BookmarkSnapshotVo getCurrentUserSnapshot(int userId) {
        int version = userApi.getVersion(userId);
        return new BookmarkSnapshotVo(userId, version, getOneBookmarkTree(userId));
    }


    @Override
    public List<Bookmark> getBookmarkListByPath(int userId, String path) {
        return bookmarkDao.getListByUserIdAndPath(userId, path);
    }


    @Override
    @Transactional(rollbackFor = Exception.class)
    public void batchDelete(int userId, List<String> pathList, List<Integer> bookmarkIdList) {
        // 在任何删除前锁定并核对目录路径，避免旧标签页按旧路径删除已经移动的目录。
        List<Integer> ids = new ArrayList<>(bookmarkIdList);
        if (!ids.isEmpty() && !new HashSet<>(bookmarkDao.getLeafIdsForUpdate(userId, ids)).containsAll(ids)) {
            throw new CustomException("书签已变更，请刷新后重试");
        }
        for (String path : pathList) {
            ids.add(requireFolderPath(userId, path).getBookmarkId());
        }
        Set<String> deleted = ids.stream().map(String::valueOf).collect(Collectors.toSet());
        for (String path : pathList) {
            bookmarkDao.getChildrenBookmarkId(userId, path).forEach(id -> deleted.add(id.toString()));
            bookmarkDao.deleteUserFolder(userId, path);
        }
        if (!ids.isEmpty()) {
            bookmarkDao.deleteUserBookmark(userId, ids);
        }
        RedisUtil.addToMq(RedisConstant.BOOKMARK_DELETE_ES, new BookmarkDeleteMessage(userId, deleted));
        userApi.versionPlus(userId);
    }

    /**
     * 路径是包含目标目录自身的完整路径。只信任当前用户已锁定的记录。
     */
    private Bookmark requireFolderPath(int userId, String path) {
        if (path == null || !path.matches("(\\.[1-9][0-9]*)+")) {
            throw new CustomException("目录路径无效");
        }
        int id;
        try {
            id = Integer.parseInt(path.substring(path.lastIndexOf('.') + 1));
        } catch (NumberFormatException e) {
            throw new CustomException("目录路径无效");
        }
        Bookmark folder = bookmarkDao.selectForUpdate(userId, id);
        if (folder == null || folder.getType() != Bookmark.FOLDER_TYPE || !path.equals(folder.getPath() + "." + id)) {
            throw new CustomException("目录已变更，请刷新后重试");
        }
        return folder;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public Bookmark addOne(Bookmark bookmark) {
        int userId = UserContextHolder.get().getUserId();
        if (!"".equals(bookmark.getPath())) {
            requireFolderPath(userId, bookmark.getPath());
        }
        Integer sort = bookmarkDao.selectMaxSort(userId, bookmark.getPath());
        bookmark.setSort(sort == null ? 1 : sort + 1);
        bookmark.setUserId(userId);
        bookmark.setCreateTime(System.currentTimeMillis());
        bookmark.setAddTime(bookmark.getCreateTime());
        bookmark.setIcon(bookmark.getType() == 1 ? "" : getIconPath(bookmark.getUrl(), bookmark.getIcon(), bookmark.getIconUrl(), true));
        //文件夹和书签都建立搜索key
        pinYinService.changeBookmark(bookmark);
        bookmarkDao.insertOne(bookmark);
        userApi.versionPlus(userId);
        if (StrUtil.isEmpty(bookmark.getIcon()) && bookmark.getType() == 0) {
            updateIconAsync(bookmark.getBookmarkId(), bookmark.getUrl(), userId);
        }
        return bookmark;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public BookmarkUpdateVo updateOne(int userId, Bookmark bookmark) {
        Bookmark current = bookmarkDao.selectForUpdate(userId, bookmark.getBookmarkId());
        if (current == null || !Objects.equals(current.getType(), bookmark.getType())) {
            throw new CustomException("书签已变更，请刷新后重试");
        }
        // 编辑表单用 null 表示未修改的字段，保留其他标签页已提交的值。
        if (bookmark.getName() == null) {
            bookmark.setName(current.getName());
        }
        if (bookmark.getUrl() == null) {
            bookmark.setUrl(current.getUrl());
        }
        bookmark.setUserId(userId);
        if (bookmark.getType() == 0) {
            pinYinService.changeBookmark(bookmark);
            bookmark.setIcon(getIconPath(bookmark.getUrl(), null, null, true));
            if (StrUtil.isEmpty(bookmark.getIcon())) {
                updateIconAsync(bookmark.getBookmarkId(), bookmark.getUrl(), userId);
            }
        }
        bookmarkDao.editBookmark(bookmark);
        userApi.versionPlus(userId);
        return new BookmarkUpdateVo(bookmark.getBookmarkId(), bookmark.getName(), bookmark.getUrl(),
                bookmark.getIcon(), bookmark.getSearchKey());
    }

    /**
     * 异步更新书签icon
     *
     * @param id     书签id
     * @param url    书签url
     * @param userId userId
     */
    private void updateIconAsync(int id, String url, int userId) {
        ThreadPoolUtil.execute(() -> updateBookmarkIconAndVersion(id, url, userId));
    }

    /**
     * 应用异步获取的icon，并失效对应书签版本
     */
    void updateBookmarkIconAndVersion(int id, String url, int userId) {
        String icon = getIconPath(url, null, null, false);
        if (StrUtil.isEmpty(icon)) {
            return;
        }
        bookmarkDao.updateIcon(id, icon);
        userApi.versionPlus(userId);
    }


    @Override
    @Transactional(rollbackFor = Exception.class)
    public void moveNode(int userId, MoveNodeBody body) {
        Bookmark node = bookmarkDao.selectForUpdate(userId, body.getBookmarkId());
        if (node == null || !node.getPath().equals(body.getSourcePath())) {
            throw new CustomException("书签已变更，请刷新后重试");
        }
        String source = node.getPath() + "." + node.getBookmarkId();
        String target = body.getTargetPath();
        if (!"".equals(target)) {
            requireFolderPath(userId, target);
            if (target.equals(source) || target.startsWith(source + ".")) {
                throw new CustomException("不能移动到自身或子目录");
            }
        }
        int sort = body.getSort();
        if (sort == -1) {
            Integer max = bookmarkDao.selectMaxSort(userId, target);
            sort = max == null ? 1 : max + 1;
        } else if (sort >= 0) {
            bookmarkDao.sortPlus(userId, target, sort);
        } else {
            throw new CustomException("排序位置无效");
        }
        if (node.getType() == Bookmark.FOLDER_TYPE && !target.equals(node.getPath())) {
            bookmarkDao.updateChildrenPath(userId, source, target + "." + node.getBookmarkId());
        }
        bookmarkDao.updatePathAndSort(userId, node.getBookmarkId(), target, sort);
        userApi.versionPlus(userId);
    }


    @Override
    public void visitNumPlus(int id) {
        VisitNumPlus item = new VisitNumPlus(UserContextHolder.get().getUserId(), id);
        RedisUtil.addToMq(RedisConstant.BOOKMARK_VISIT_NUM_PLUS, JsonUtil.obj2String(item));
    }

    @Override
    public List<Bookmark> userPopular(int num) {
        return bookmarkDao.selectPopular(UserContextHolder.get().getUserId(), num);
    }

    @Override
    public void updateUserBookmarkIcon(int userId) {
        log.info("开始更新:{}", userId);
        int lastId = 0;
        List<Bookmark> page;
        while (!(page = bookmarkDao.selectUserNoIcon(userId, lastId, 100)).isEmpty()) {
            // 更新成功后记录会退出查询结果，始终按主键继续，失败项留待下次重试。
            lastId = page.getLast().getBookmarkId();
            List<Bookmark> updates = new ArrayList<>();
            for (Bookmark item : page) {
                String icon = getIconPath(item.getUrl(), null, null, false);
                if (StrUtil.isNotEmpty(icon)) {
                    item.setIcon(icon);
                    updates.add(item);
                }
            }
            if (!updates.isEmpty() && bookmarkDao.fillMissingIcons(userId, updates) > 0) {
                userApi.versionPlus(userId);
            }
        }
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public Set<String> dealBadBookmark(boolean delete, int userId) {
        List<Bookmark> bookmarks = bookmarkDao.selectBookmarkIdPathByUserId(userId, delete);
        Set<String> folders = new HashSet<>();
        for (Bookmark item : bookmarks) {
            if (item.getType() == Bookmark.FOLDER_TYPE) {
                folders.add(item.getPath() + "." + item.getBookmarkId());
            }
        }
        Set<String> badPaths = new HashSet<>();
        List<Integer> badIds = new ArrayList<>();
        for (Bookmark item : bookmarks) {
            String path = item.getPath();
            while (!path.isEmpty()) {
                if (!folders.contains(path)) {
                    badPaths.add(item.getPath());
                    badIds.add(item.getBookmarkId());
                    break;
                }
                path = path.substring(0, path.lastIndexOf('.'));
            }
        }
        // 清理时重新检查并锁定当前账号记录，仅按确认异常的 ID 删除。
        if (delete && !badIds.isEmpty()) {
            for (int i = 0; i < badIds.size(); i += 1000) {
                bookmarkDao.deleteUserBookmark(userId, badIds.subList(i, Math.min(i + 1000, badIds.size())));
            }
            userApi.versionPlus(userId);
        }
        return badPaths;
    }

    @Override
    public long countBookmarkByUserId(int userId) {
        return bookmarkDao.countBookmarkByUserId(userId);
    }

    /**
     * 获取icon,通过网络获取，或者从base64还原
     *
     * @param url     书签url路径
     * @param icon    base64编码的icon
     * @param iconUrl base64编码的文件，文件名,用于获取文件名后缀
     * @param quick   是否快速获取
     * @return {@link String}
     * @author fanxb
     */
    private String getIconPath(String url, String icon, String iconUrl, boolean quick) {
        String host;
        try {
            URL urlObj = new URL(url);
            host = urlObj.getAuthority();
        } catch (Exception e) {
            log.warn("url无法解析出domain:{}", url);
            return "";
        }
        if (StrUtil.isNotBlank(icon)) {
            //优先从base64还原出图片
            try {
                byte[] b = Base64Decoder.decode(icon.substring(icon.indexOf(",") + 1));
                String iconPath = saveToFile(iconUrl, host, b);
                hostIconDao.deleteByHost(host);
                hostIconDao.insert(host, iconPath);
                return iconPath;
            } catch (Exception e) {
                log.error("解析base64获取icon故障:{}", iconUrl, e);
            }
        }

        String iconPath = hostIconDao.selectByHost(host);
        if (iconPath != null) {
            return iconPath;
        }
        //再根据url解析
        iconPath = saveFile(host, urlIconAddress + "/icon?url=" + host + "&size=16..128..256", quick);
        if (StrUtil.isNotEmpty(iconPath)) {
            hostIconDao.insert(host, iconPath);
        }
        return iconPath;
    }

    /**
     * 保存文件到icon路径
     *
     * @param host  host
     * @param url   url
     * @param quick 是否快速获取,快速获取超时时间1s
     * @return {@link String}
     * @author FleyX
     */
    private String saveFile(String host, String url, boolean quick) {
        try (Response res = (quick ? HttpUtil.getSHORT_CLIENT() : HttpUtil.getClient(false)).newCall(new Request.Builder().url(url)
                .header("user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/100.0.4896.75 Safari/537.36 Edg/100.0.1185.36")
                .get().build()).execute()) {
            assert res.body() != null;
            if (!HttpUtil.checkIsOk(res.code())) {
                throw new CustomException("请求错误:" + res.code());
            }
            byte[] data = res.body().byteStream().readAllBytes();
            if (data.length > 0) {
                String iconUrl = new URL(res.request().url().toString()).getPath();
                return saveToFile(iconUrl, host, data);
            } else {
                log.info("未获取到icon:{}", url);
            }
        } catch (SocketTimeoutException timeoutException) {
            log.info("获取icon超时：{}", host);
        } catch (Exception e) {
            log.error("url获取icon故障:{}", url, e);
        }
        return "";
    }


    // 图标服务可能直接从 /icon 返回图片，重定向后的路径也不一定带扩展名。
    static String iconExtension(String iconUrl) {
        String extension = FileUtil.extName(iconUrl);
        return extension != null && extension.matches("[a-zA-Z0-9]{1,8}") ? "." + extension : ".png";
    }

    /**
     * 保存到文件中
     *
     * @param iconUrl icon文件名
     * @param host    host
     * @param b       数据
     * @return {@link String}
     * @author FleyX
     */
    private String saveToFile(String iconUrl, String host, byte[] b) {
        String fileName = host.replace(":", ".") + iconExtension(iconUrl);
        String filePath = Paths.get(FileConstant.FAVICON_PATH, host.replace("www", "").replaceAll("\\.", "").substring(0, 2), fileName).toString();
        FileUtil.writeBytes(b, Paths.get(CommonConstant.fileSavePath, filePath).toString());
        return File.separator + filePath;
    }
}
