package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncItemDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncPairDao;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncCopyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncItemPo;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncMergeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncNodeVo;
import com.fanxb.bookmark.business.bookmark.service.BookmarkSyncService;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;

/**
 * Chrome 首次同步合并服务
 *
 * @author fanxb
 */
@Service
@RequiredArgsConstructor
public class BookmarkSyncServiceImpl implements BookmarkSyncService {
    private static final int MAX_NAME_LENGTH = 2000;
    private static final int MAX_PATH_LENGTH = 500;
    private static final int MAX_TEXT_BYTES = 65535;

    private final BookmarkDao bookmarkDao;
    private final BookmarkSyncPairDao pairDao;
    private final BookmarkSyncItemDao itemDao;
    private final PinYinService pinYinService;
    private final UserApi userApi;

    @Override
    @Transactional(rollbackFor = Exception.class)
    public BookmarkSyncMergeVo merge(int userId, BookmarkSyncMergeBody body) {
        ChromeTreeIndex chromeTree = validateChromeTree(body);

        // 同一应用目录上的并发提交必须先串行化，再读取和修改子树。
        Bookmark appRoot = bookmarkDao.selectForUpdate(userId, body.getAppRootBookmarkId());
        if (appRoot == null) {
            throw new CustomException("应用同步目录不存在或无权访问");
        }
        if (!Objects.equals(Bookmark.FOLDER_TYPE, appRoot.getType())) {
            throw new CustomException("所选应用书签不是目录");
        }

        BookmarkSyncPairPo pair = loadOrCreatePair(userId, body);
        String rootPath = appRoot.getPath() + "." + appRoot.getBookmarkId();
        List<Bookmark> descendants = bookmarkDao.getSubtreeByPath(userId, rootPath);
        Map<String, List<Bookmark>> appChildren = groupByPath(descendants);
        MergeContext context = new MergeContext(pair.getPairId(), appChildren, userId);
        indexApplicationNodes(context, descendants);

        loadItemMappings(context);
        loadCopyAssociations(context, body.getCopyAssociations(), chromeTree);
        mergeChildren(context, rootPath, body.getChromeRootId(), body.getChromeTree(), chromeTree);
        validateCopyAssociationsApplied(context);

        if (context.written) {
            userApi.versionPlus(userId);
        }
        return new BookmarkSyncMergeVo(pair.getPairId(), buildProjection(context, rootPath));
    }

    private ChromeTreeIndex validateChromeTree(BookmarkSyncMergeBody body) {
        if (body.getChromeRootId() == null || body.getChromeRootId().isBlank()) {
            throw new CustomException("Chrome 根目录 id 不能为空");
        }
        Set<String> ids = new HashSet<>();
        ids.add(body.getChromeRootId());
        Map<String, BookmarkSyncNodeBody> nodes = new HashMap<>();
        Map<String, String> parents = new HashMap<>();
        validateNodes(body.getChromeTree(), body.getChromeRootId(), ids, nodes, parents, 0);
        return new ChromeTreeIndex(nodes, parents);
    }

    private void validateNodes(List<BookmarkSyncNodeBody> nodes, String parentId, Set<String> ids,
            Map<String, BookmarkSyncNodeBody> nodeIndex, Map<String, String> parentIndex, int depth) {
        if (nodes == null) {
            return;
        }
        if (depth > 100) {
            throw new CustomException("Chrome 目录层级过深，无法保存");
        }
        for (BookmarkSyncNodeBody node : nodes) {
            if (node == null || node.getId() == null || node.getId().isBlank()) {
                throw new CustomException("Chrome 节点 id 不能为空");
            }
            if (node.getId().length() > 255) {
                throw new CustomException("Chrome 节点 id 超过数据库长度限制");
            }
            if (!ids.add(node.getId())) {
                throw new CustomException("Chrome 子树存在重复节点 id：" + node.getId());
            }
            if (node.getTitle() == null) {
                throw new CustomException("Chrome 节点标题不能为空");
            }
            if (node.getTitle().codePointCount(0, node.getTitle().length()) > MAX_NAME_LENGTH) {
                throw new CustomException("Chrome 节点标题超过数据库长度限制：" + node.getTitle());
            }
            boolean isBookmark = node.getUrl() != null;
            if (!isBookmark && node.getChildren() == null) {
                node.setChildren(new ArrayList<>());
            }
            if (isBookmark && node.getChildren() != null && !node.getChildren().isEmpty()) {
                throw new CustomException("Chrome 书签节点不能包含子节点：" + node.getTitle());
            }
            if (isBookmark && utf8Length(node.getUrl()) > MAX_TEXT_BYTES) {
                throw new CustomException("Chrome 书签网址超过数据库长度限制：" + node.getTitle());
            }
            nodeIndex.put(node.getId(), node);
            parentIndex.put(node.getId(), parentId);
            validateNodes(node.getChildren(), node.getId(), ids, nodeIndex, parentIndex, depth + 1);
        }
    }

    private BookmarkSyncPairPo loadOrCreatePair(int userId, BookmarkSyncMergeBody body) {
        BookmarkSyncPairPo pair = pairDao.selectByPairId(body.getPairId());
        if (pair != null) {
            boolean sameBinding = Objects.equals(pair.getUserId(), userId)
                    && Objects.equals(pair.getProfileUuid(), body.getProfileUuid())
                    && Objects.equals(pair.getChromeRootId(), body.getChromeRootId())
                    && Objects.equals(pair.getAppRootBookmarkId(), body.getAppRootBookmarkId());
            if (!sameBinding) {
                throw new CustomException("配对标识已绑定到其他目录或账号");
            }
            return pair;
        }

        BookmarkSyncPairPo chromePair = pairDao.selectByChromeRoot(userId, body.getProfileUuid(), body.getChromeRootId());
        if (chromePair != null) {
            throw new CustomException("该 Chrome 目录已建立同步配对");
        }
        BookmarkSyncPairPo appPair = pairDao.selectByAppRoot(userId, body.getProfileUuid(), body.getAppRootBookmarkId());
        if (appPair != null) {
            throw new CustomException("该应用目录已在该 Chrome 配置文件建立同步配对");
        }

        long now = System.currentTimeMillis();
        pair = new BookmarkSyncPairPo();
        pair.setPairId(body.getPairId());
        pair.setUserId(userId);
        pair.setProfileUuid(body.getProfileUuid());
        pair.setChromeRootId(body.getChromeRootId());
        pair.setAppRootBookmarkId(body.getAppRootBookmarkId());
        pair.setCreateTime(now);
        pair.setUpdateTime(now);
        pairDao.insert(pair);
        return pair;
    }

    private void indexApplicationNodes(MergeContext context, List<Bookmark> bookmarks) {
        if (bookmarks == null) {
            return;
        }
        for (Bookmark bookmark : bookmarks) {
            context.appNodesById.put(bookmark.getBookmarkId(), bookmark);
        }
    }

    private void loadItemMappings(MergeContext context) {
        List<BookmarkSyncItemPo> items = itemDao.selectByPairId(context.pairId);
        if (items == null) {
            return;
        }
        for (BookmarkSyncItemPo item : items) {
            if (context.appItems.putIfAbsent(item.getAppBookmarkId(), item) != null
                    || context.chromeToApp.putIfAbsent(item.getChromeId(), item.getAppBookmarkId()) != null) {
                throw new CustomException("同步条目对应关系异常，请联系管理员");
            }
            context.appToChrome.put(item.getAppBookmarkId(), item.getChromeId());
        }
    }

    private void loadCopyAssociations(MergeContext context, List<BookmarkSyncCopyBody> associations,
            ChromeTreeIndex chromeTree) {
        if (associations == null || associations.isEmpty()) {
            return;
        }
        Set<String> chromeIds = new HashSet<>();
        for (BookmarkSyncCopyBody association : associations) {
            if (association == null || association.getAppBookmarkId() == null || association.getChromeId() == null) {
                throw new CustomException("复制条目对应关系不完整");
            }
            if (!chromeIds.add(association.getChromeId())
                    || context.copyByAppId.putIfAbsent(association.getAppBookmarkId(), association) != null) {
                throw new CustomException("复制条目对应关系存在重复项");
            }
            if (!context.appNodesById.containsKey(association.getAppBookmarkId())) {
                throw new CustomException("复制条目不在当前应用同步目录内");
            }
            String actualChromeParentId = chromeTree.parents.get(association.getChromeId());
            if (actualChromeParentId == null
                    || !Objects.equals(actualChromeParentId, association.getChromeParentId())) {
                throw new CustomException("复制条目不在当前 Chrome 同步目录位置");
            }
            context.copyByChromeId.put(association.getChromeId(), association);
        }
    }

    private void mergeChildren(MergeContext context, String parentPath, String parentChromeId,
            List<BookmarkSyncNodeBody> chromeChildren, ChromeTreeIndex chromeTree) {
        if (chromeChildren == null) {
            return;
        }
        List<Bookmark> appChildren = context.appChildren.computeIfAbsent(parentPath, key -> new ArrayList<>());
        appChildren.sort(BookmarkSyncServiceImpl::compareBookmark);

        Map<Integer, Bookmark> appById = new HashMap<>();
        for (Bookmark bookmark : appChildren) {
            appById.put(bookmark.getBookmarkId(), bookmark);
        }

        // 先按当前父目录校验旧对应关系；父目录失效时，其整个后代对应关系同时失效。
        for (Bookmark appNode : appChildren) {
            String mappedChromeId = context.appToChrome.get(appNode.getBookmarkId());
            if (mappedChromeId != null
                    && !Objects.equals(chromeTree.parents.get(mappedChromeId), parentChromeId)) {
                discardMappingAndDescendants(context, appNode.getBookmarkId());
            }
        }

        Set<Integer> matchedAppIds = new HashSet<>();
        Set<String> matchedChromeIds = new HashSet<>();
        List<NodePair> exactPairs = new ArrayList<>();
        for (BookmarkSyncNodeBody chromeNode : chromeChildren) {
            Integer appId = context.chromeToApp.get(chromeNode.getId());
            if (appId == null) {
                continue;
            }
            Bookmark appNode = appById.get(appId);
            if (appNode == null || !Objects.equals(context.appToChrome.get(appId), chromeNode.getId())
                    || !sameNodeType(appNode, chromeNode)) {
                discardMappingAndDescendants(context, appId);
                continue;
            }
            exactPairs.add(new NodePair(appNode, chromeNode));
            matchedAppIds.add(appId);
            matchedChromeIds.add(chromeNode.getId());
        }
        for (NodePair pair : exactPairs) {
            rememberMapping(context, pair.app().getBookmarkId(), pair.chrome().getId());
        }

        // 插件已创建但未及落库的复制关系优先于标题/网址重新配对。
        List<NodePair> copiedPairs = new ArrayList<>();
        for (BookmarkSyncNodeBody chromeNode : chromeChildren) {
            if (matchedChromeIds.contains(chromeNode.getId())) {
                continue;
            }
            BookmarkSyncCopyBody copy = context.copyByChromeId.get(chromeNode.getId());
            if (copy == null || !Objects.equals(copy.getChromeParentId(), parentChromeId)) {
                continue;
            }
            Bookmark appNode = appById.get(copy.getAppBookmarkId());
            if (appNode == null || matchedAppIds.contains(appNode.getBookmarkId())) {
                continue;
            }
            if (!sameNodeType(appNode, chromeNode)) {
                continue;
            }
            copiedPairs.add(new NodePair(appNode, chromeNode));
            matchedAppIds.add(appNode.getBookmarkId());
            matchedChromeIds.add(chromeNode.getId());
        }
        for (NodePair pair : copiedPairs) {
            rememberMapping(context, pair.app().getBookmarkId(), pair.chrome().getId());
        }

        Map<String, Deque<Bookmark>> appByMatchKey = new LinkedHashMap<>();
        for (Bookmark appNode : appChildren) {
            if (!matchedAppIds.contains(appNode.getBookmarkId())) {
                appByMatchKey.computeIfAbsent(matchKey(appNode), key -> new ArrayDeque<>()).addLast(appNode);
            }
        }

        List<NodePair> matchedByContent = new ArrayList<>();
        List<BookmarkSyncNodeBody> chromeOnlyNodes = new ArrayList<>();
        for (BookmarkSyncNodeBody chromeNode : chromeChildren) {
            if (matchedChromeIds.contains(chromeNode.getId())) {
                continue;
            }
            Deque<Bookmark> candidates = appByMatchKey.get(matchKey(chromeNode));
            Bookmark appNode = candidates == null ? null : candidates.pollFirst();
            while (appNode != null && !matchedAppIds.add(appNode.getBookmarkId())) {
                appNode = candidates.pollFirst();
            }
            if (appNode == null) {
                chromeOnlyNodes.add(chromeNode);
                continue;
            }
            matchedByContent.add(new NodePair(appNode, chromeNode));
            matchedChromeIds.add(chromeNode.getId());
        }
        for (NodePair pair : matchedByContent) {
            rememberMapping(context, pair.app().getBookmarkId(), pair.chrome().getId());
        }

        int maxSort = appChildren.stream().map(Bookmark::getSort).filter(Objects::nonNull)
                .max(Integer::compareTo).orElse(0);
        int nextSort = maxSort + 1;
        List<NodePair> insertedPairs = new ArrayList<>();
        for (BookmarkSyncNodeBody chromeNode : chromeOnlyNodes) {
            Bookmark inserted = insertNode(context, parentPath, chromeNode, nextSort++);
            appChildren.add(inserted);
            insertedPairs.add(new NodePair(inserted, chromeNode));
            rememberMapping(context, inserted.getBookmarkId(), chromeNode.getId());
        }

        // 父级对应关系确定后再进入子目录，确保旧映射只能沿当前目录树向下解析。
        List<NodePair> deskCandidates = new ArrayList<>();
        deskCandidates.addAll(exactPairs);
        deskCandidates.addAll(copiedPairs);
        deskCandidates.addAll(matchedByContent);
        deskCandidates.addAll(insertedPairs);
        for (NodePair pair : deskCandidates) {
            if (isFolder(pair.app())) {
                mergeChildren(context, childPath(parentPath, pair.app()), pair.chrome().getId(),
                        pair.chrome().getChildren(), chromeTree);
            }
        }
    }

    private void validateCopyAssociationsApplied(MergeContext context) {
        for (BookmarkSyncCopyBody association : context.copyByAppId.values()) {
            String mappedChromeId = context.appToChrome.get(association.getAppBookmarkId());
            Integer mappedAppId = context.chromeToApp.get(association.getChromeId());
            boolean applied = Objects.equals(mappedChromeId, association.getChromeId())
                    && Objects.equals(mappedAppId, association.getAppBookmarkId());
            // 仍有效的既有对应关系优先于插件提交的复制关系，冲突时保留原关系。
            boolean priorMappingWins = !applied && (mappedChromeId != null || mappedAppId != null);
            if (!applied && !priorMappingWins) {
                throw new CustomException("复制条目对应关系与当前书签位置不一致，请重试");
            }
        }
    }

    private Bookmark insertNode(MergeContext context, String parentPath, BookmarkSyncNodeBody chromeNode, int sort) {
        long now = System.currentTimeMillis();
        Bookmark bookmark = new Bookmark();
        bookmark.setUserId(context.userId);
        bookmark.setPath(parentPath);
        bookmark.setType(chromeNode.getUrl() == null ? Bookmark.FOLDER_TYPE : Bookmark.BOOKMARK_TYPE);
        bookmark.setName(chromeNode.getTitle());
        bookmark.setUrl(chromeNode.getUrl() == null ? "" : chromeNode.getUrl());
        bookmark.setIcon("");
        bookmark.setSort(sort);
        bookmark.setAddTime(now);
        bookmark.setCreateTime(now);
        bookmark.setSearchKey("");
        pinYinService.changeBookmark(bookmark);
        validateStoredNode(bookmark, parentPath);
        bookmarkDao.insertOne(bookmark);
        if (bookmark.getBookmarkId() == null) {
            throw new CustomException("保存同步节点失败：" + chromeNode.getTitle());
        }
        context.appNodesById.put(bookmark.getBookmarkId(), bookmark);
        context.written = true;
        return bookmark;
    }

    private void validateStoredNode(Bookmark bookmark, String parentPath) {
        if (parentPath.length() > MAX_PATH_LENGTH) {
            throw new CustomException("Chrome 目录路径超过数据库长度限制：" + bookmark.getName());
        }
        if (bookmark.getName().codePointCount(0, bookmark.getName().length()) > MAX_NAME_LENGTH) {
            throw new CustomException("Chrome 节点标题超过数据库长度限制：" + bookmark.getName());
        }
        if (bookmark.getSearchKey().getBytes(StandardCharsets.UTF_8).length > MAX_TEXT_BYTES) {
            throw new CustomException("Chrome 节点搜索索引超过数据库长度限制：" + bookmark.getName());
        }
        if (bookmark.getUrl().getBytes(StandardCharsets.UTF_8).length > MAX_TEXT_BYTES) {
            throw new CustomException("Chrome 书签网址超过数据库长度限制：" + bookmark.getName());
        }
    }

    private void rememberMapping(MergeContext context, int appId, String chromeId) {
        String oldChromeId = context.appToChrome.get(appId);
        Integer oldAppId = context.chromeToApp.get(chromeId);
        if (Objects.equals(oldChromeId, chromeId)) {
            return;
        }
        if (oldChromeId != null || oldAppId != null) {
            throw new CustomException("同步条目对应关系冲突，请重试");
        }
        BookmarkSyncItemPo item = new BookmarkSyncItemPo();
        item.setPairId(context.pairId);
        item.setAppBookmarkId(appId);
        item.setChromeId(chromeId);
        item.setCreateTime(System.currentTimeMillis());
        itemDao.insert(item);
        context.appItems.put(appId, item);
        context.appToChrome.put(appId, chromeId);
        context.chromeToApp.put(chromeId, appId);
    }

    private void discardMappingAndDescendants(MergeContext context, Integer appId) {
        if (appId == null) {
            return;
        }
        Bookmark appNode = context.appNodesById.get(appId);
        if (appNode != null && isFolder(appNode)) {
            String folderPath = appNode.getPath() + "." + appNode.getBookmarkId();
            List<Bookmark> children = context.appChildren.get(folderPath);
            if (children != null) {
                for (Bookmark child : children) {
                    discardMappingAndDescendants(context, child.getBookmarkId());
                }
            }
        }
        String chromeId = context.appToChrome.remove(appId);
        BookmarkSyncItemPo item = context.appItems.remove(appId);
        if (chromeId != null && Objects.equals(context.chromeToApp.get(chromeId), appId)) {
            context.chromeToApp.remove(chromeId);
        }
        if (item != null && item.getId() != null) {
            itemDao.deleteById(item.getId());
        }
    }

    private List<BookmarkSyncNodeVo> buildProjection(MergeContext context, String parentPath) {
        List<Bookmark> children = new ArrayList<>(context.appChildren.getOrDefault(parentPath, List.of()));
        children.sort(BookmarkSyncServiceImpl::compareBookmark);
        List<BookmarkSyncNodeVo> result = new ArrayList<>(children.size());
        for (Bookmark bookmark : children) {
            BookmarkSyncNodeVo node = new BookmarkSyncNodeVo();
            node.setAppId(bookmark.getBookmarkId());
            node.setChromeId(context.appToChrome.get(bookmark.getBookmarkId()));
            node.setTitle(bookmark.getName());
            if (isFolder(bookmark)) {
                node.setChildren(buildProjection(context, childPath(parentPath, bookmark)));
            } else {
                node.setUrl(bookmark.getUrl());
            }
            result.add(node);
        }
        return result;
    }

    private Map<String, List<Bookmark>> groupByPath(List<Bookmark> bookmarks) {
        Map<String, List<Bookmark>> result = new HashMap<>();
        if (bookmarks == null) {
            return result;
        }
        for (Bookmark bookmark : bookmarks) {
            result.computeIfAbsent(bookmark.getPath(), key -> new ArrayList<>()).add(bookmark);
        }
        return result;
    }

    private static boolean sameNodeType(Bookmark bookmark, BookmarkSyncNodeBody node) {
        return isFolder(bookmark) == (node.getUrl() == null);
    }

    private static String matchKey(Bookmark bookmark) {
        return matchKey(bookmark.getName(), isFolder(bookmark) ? null : bookmark.getUrl());
    }

    private static String matchKey(BookmarkSyncNodeBody node) {
        return matchKey(node.getTitle(), node.getUrl());
    }

    private static String matchKey(String title, String url) {
        return url == null ? "folder:" + title : "bookmark:" + title + "\u0000" + url;
    }

    private static boolean isFolder(Bookmark bookmark) {
        return Objects.equals(Bookmark.FOLDER_TYPE, bookmark.getType());
    }

    private static String childPath(String parentPath, Bookmark bookmark) {
        String path = parentPath + "." + bookmark.getBookmarkId();
        if (path.length() > MAX_PATH_LENGTH) {
            throw new CustomException("Chrome 目录路径超过数据库长度限制：" + bookmark.getName());
        }
        return path;
    }

    private static int compareBookmark(Bookmark left, Bookmark right) {
        int leftSort = left.getSort() == null ? Integer.MAX_VALUE : left.getSort();
        int rightSort = right.getSort() == null ? Integer.MAX_VALUE : right.getSort();
        int sortResult = Integer.compare(leftSort, rightSort);
        if (sortResult != 0) {
            return sortResult;
        }
        return Integer.compare(left.getBookmarkId() == null ? 0 : left.getBookmarkId(),
                right.getBookmarkId() == null ? 0 : right.getBookmarkId());
    }

    private static int utf8Length(String value) {
        return value == null ? 0 : value.getBytes(StandardCharsets.UTF_8).length;
    }

    private record ChromeTreeIndex(Map<String, BookmarkSyncNodeBody> nodes, Map<String, String> parents) {
    }

    private record NodePair(Bookmark app, BookmarkSyncNodeBody chrome) {
    }

    private static class MergeContext {
        private final int userId;
        private final String pairId;
        private final Map<String, List<Bookmark>> appChildren;
        private final Map<Integer, Bookmark> appNodesById = new HashMap<>();
        private final Map<Integer, BookmarkSyncItemPo> appItems = new HashMap<>();
        private final Map<Integer, String> appToChrome = new HashMap<>();
        private final Map<String, Integer> chromeToApp = new HashMap<>();
        private final Map<Integer, BookmarkSyncCopyBody> copyByAppId = new HashMap<>();
        private final Map<String, BookmarkSyncCopyBody> copyByChromeId = new HashMap<>();
        private boolean written;

        private MergeContext(String pairId, Map<String, List<Bookmark>> appChildren, int userId) {
            this.pairId = pairId;
            this.appChildren = appChildren;
            this.userId = userId;
        }
    }
}
