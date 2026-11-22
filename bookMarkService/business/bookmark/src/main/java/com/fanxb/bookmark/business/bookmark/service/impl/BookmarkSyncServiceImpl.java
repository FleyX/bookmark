package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncItemDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncPairDao;
import com.fanxb.bookmark.business.bookmark.constant.BookmarkSyncOverwriteDirection;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncCopyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteConfirmBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteFinalizeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwritePreviewBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncUnpairBody;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncItemPo;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncAcceptedOperationVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncAffectedProfileVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncApplyVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncMergeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncNodeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteConfirmVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteFinalizeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwritePreviewVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteReceiptVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncStateVo;
import com.fanxb.bookmark.business.bookmark.service.BookmarkSyncService;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.JsonUtil;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.net.URI;
import java.net.URISyntaxException;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.Deque;
import java.util.HashMap;
import java.util.HashSet;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.TreeSet;
import java.util.regex.Pattern;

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
    private static final int MAX_TREE_NODES = 10000;
    private static final Pattern UUID_PATTERN = Pattern.compile(
            "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$");

    private final BookmarkDao bookmarkDao;
    private final BookmarkSyncPairDao pairDao;
    private final BookmarkSyncItemDao itemDao;
    private final PinYinService pinYinService;
    private final UserApi userApi;

    @Override
    @Transactional(rollbackFor = Exception.class)
    public BookmarkSyncMergeVo merge(int userId, BookmarkSyncMergeBody body) {
        ChromeTreeIndex chromeTree = validateChromeTree(body);

        // 同一配置文件的配对准入必须先加锁，避免并发请求同时通过应用目录范围校验。
        List<BookmarkSyncPairPo> profilePairs = loadProfilePairsForUpdate(userId, body.getProfileUuid());
        BookmarkSyncPairPo pair = pairDao.selectByPairId(body.getPairId());
        if (pair != null) {
            validatePairBinding(pair, userId, body.getProfileUuid(), body.getChromeRootId(),
                    body.getAppRootBookmarkId());
            appendPair(profilePairs, pair);
        } else {
            validateNewPairBinding(profilePairs, body);
        }

        Map<Integer, Bookmark> profileRoots = lockProfileRoots(userId, profilePairs, body.getAppRootBookmarkId());
        Bookmark appRoot = profileRoots.get(body.getAppRootBookmarkId());
        if (appRoot == null) {
            throw new CustomException("应用同步目录不存在或无权访问");
        }
        if (!Objects.equals(Bookmark.FOLDER_TYPE, appRoot.getType())) {
            throw new CustomException("所选应用书签不是目录");
        }
        validateApplicationScope(pair, appRoot, profilePairs, profileRoots);

        pair = loadOrCreatePair(userId, body, profilePairs);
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

    @Override
    public BookmarkSyncOverwritePreviewVo previewOverwrite(int userId, BookmarkSyncOverwritePreviewBody body) {
        if (body == null) {
            throw new CustomException("覆盖预览请求不能为空");
        }
        validatePairParameters(body.getPairId(), body.getProfileUuid());
        validateChromeTree(body.getChromeRootId(), body.getChromeTree());
        OverwriteInput input = new OverwriteInput(body.getPairId(), body.getReplacementPairId(),
                body.getProfileUuid(), body.getChromeRootId(), body.getChromeRootTitle(),
                body.getChromeRootParentId(), body.getAppRootBookmarkId(), body.getDirection(),
                body.getChromeTree());
        List<BookmarkSyncPairPo> pairs = loadUserPairs(userId);
        validateReplacementReference(pairs, input);
        BookmarkSyncPairPo pair = findPair(pairs, body.getPairId());
        if (pair != null) {
            validatePairBinding(pair, userId, body.getProfileUuid(), body.getChromeRootId(),
                    body.getAppRootBookmarkId());
        }
        Bookmark root = bookmarkDao.selectByUserAndId(userId, body.getAppRootBookmarkId());
        requireOverwriteRoot(root);
        Map<Integer, Bookmark> pairRoots = loadPairRoots(userId, pairs, root);
        validateOverwriteRegistration(root, input, pairs, pairRoots);
        ApplicationSnapshot snapshot = loadApplicationSnapshot(root);
        SyncMappingContext mappings = pair == null || isPendingApplicationOverwrite(pair)
                ? new SyncMappingContext() : loadSyncMappings(pair.getPairId());
        return buildOverwritePreview(userId, input, root, snapshot, mappings, pairs, pairRoots);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public BookmarkSyncOverwriteConfirmVo confirmOverwrite(int userId, BookmarkSyncOverwriteConfirmBody body) {
        if (body == null) {
            throw new CustomException("覆盖确认请求不能为空");
        }
        validatePairParameters(body.getPairId(), body.getProfileUuid());
        String operationId = normalizeRequiredOperationId(body.getOperationId());
        OverwriteInput input = new OverwriteInput(body.getPairId(), body.getReplacementPairId(),
                body.getProfileUuid(), body.getChromeRootId(), body.getChromeRootTitle(),
                body.getChromeRootParentId(), body.getAppRootBookmarkId(), body.getDirection(),
                body.getChromeTree());
        validateChromeTree(body.getChromeRootId(), body.getChromeTree());

        List<BookmarkSyncPairPo> pairs = loadUserPairsForUpdate(userId);
        validateReplacementReference(pairs, input);
        BookmarkSyncPairPo pair = pairDao.selectByPairId(body.getPairId());
        boolean reconfirmPendingApplication = false;
        boolean replayMismatch = false;
        if (pair != null) {
            validatePairBinding(pair, userId, body.getProfileUuid(), body.getChromeRootId(),
                    body.getAppRootBookmarkId());
            BookmarkSyncOverwriteReceiptVo receipt = findOverwriteReceipt(pair, operationId);
            if (receipt != null && matchesOverwriteReceipt(receipt, body)) {
                return BookmarkSyncOverwriteConfirmVo.accepted(pair.getPairId(), operationId, receipt.getRevision(),
                        receipt.getTree(), true);
            }
            if (body.isReceiptOnly()) {
                return BookmarkSyncOverwriteConfirmVo.stale(null);
            }
            replayMismatch = receipt != null;
            reconfirmPendingApplication = isPendingApplicationOverwrite(pair)
                    && BookmarkSyncOverwriteDirection.KEEP_APP.equals(body.getDirection());
            if (!reconfirmPendingApplication && (receipt == null || replayMismatch)) {
                throw new CustomException("同步目录对已建立，请重新开始首次同步");
            }
        }
        if (body.isReceiptOnly()) {
            return BookmarkSyncOverwriteConfirmVo.stale(null);
        }

        // 账号注册表锁后按 id 升序锁定全部已注册应用根目录，影响计算不得读取旧快照。
        Map<Integer, Bookmark> pairRoots = lockAllPairRoots(userId, pairs, body.getAppRootBookmarkId());
        Bookmark root = pairRoots.get(body.getAppRootBookmarkId());
        requireOverwriteRoot(root);
        validateOverwriteRegistration(root, input, pairs, pairRoots);
        String rootPath = root.getPath() + "." + root.getBookmarkId();
        ApplicationSnapshot snapshot = new ApplicationSnapshot(root, rootPath,
                bookmarkDao.getSubtreeByPathForUpdate(userId, rootPath));
        SyncMappingContext mappings = new SyncMappingContext();
        List<BookmarkSyncNodeVo> appTree = buildProjection(snapshot, mappings, snapshot.rootPath());
        String appRevision = calculateApplicationRevision(appTree);
        List<BookmarkSyncAffectedProfileVo> affected = affectedProfiles(input.pairId(), input.replacementPairId(),
                root, pairs, pairRoots);
        String fingerprint = calculateOverwriteFingerprint(userId, input, root, appRevision, affected);
        if (replayMismatch || !Objects.equals(fingerprint, body.getFingerprint())) {
            BookmarkSyncOverwritePreviewVo fresh = buildOverwritePreview(userId, input, root, snapshot, mappings,
                    pairs, pairRoots);
            return BookmarkSyncOverwriteConfirmVo.stale(fresh);
        }

        OverwritePlan plan = buildOverwritePlan(body.getDirection(), appTree, body.getChromeTree());
        if (reconfirmPendingApplication) {
            clearOverwriteMappings(pair.getPairId());
        } else {
            BookmarkSyncPairPo replacedPair = findPair(pairs, input.replacementPairId());
            if (replacedPair != null && pairDao.deleteById(replacedPair.getId()) != 1) {
                throw new CustomException("解除原同步目录对失败，请重试");
            }
            pair = createOverwritePair(userId, input);
        }
        if (BookmarkSyncOverwriteDirection.KEEP_BROWSER.equals(body.getDirection())) {
            BookmarkSyncApplyBody applyBody = overwriteApplyBody(body.getPairId(), body.getProfileUuid(),
                    appRevision, operationId, plan.tree());
            DesiredTree desired = validateDesiredTree(applyBody, snapshot, mappings, pair);
            ApplyContext context = new ApplyContext(userId, pair.getPairId(), snapshot, mappings);
            deleteStaleMappings(context);
            applyChildren(context, snapshot.rootPath(), desired.nodes());
            deleteObsoleteNodes(context, desired.existingAppIds());
            List<BookmarkSyncNodeVo> applied = buildAppliedProjection(desired.nodes());
            String revision = calculateRevision(applied);
            recordOverwriteReceipt(pair, operationId, body.getDirection(), body.getFingerprint(), body.getChromeTree(),
                    revision, plan.deletedCount(), affected, applied);
            if (context.applicationWritten) {
                userApi.versionPlus(userId);
            }
            return BookmarkSyncOverwriteConfirmVo.accepted(pair.getPairId(), operationId, revision, applied, false);
        }

        BookmarkSyncApplyBody applyBody = overwriteApplyBody(body.getPairId(), body.getProfileUuid(), appRevision,
                operationId, plan.tree());
        DesiredTree desired = validateDesiredTree(applyBody, snapshot, mappings, pair);
        ApplyContext context = new ApplyContext(userId, pair.getPairId(), snapshot, mappings);
        ensureOverwriteMappings(context, desired.nodes());
        List<BookmarkSyncNodeVo> tree = buildAppliedProjection(desired.nodes());
        recordOverwriteReceipt(pair, operationId, body.getDirection(), body.getFingerprint(), body.getChromeTree(),
                appRevision, plan.deletedCount(), affected, tree);
        return BookmarkSyncOverwriteConfirmVo.accepted(pair.getPairId(), operationId, appRevision, tree, false);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public BookmarkSyncOverwriteFinalizeVo finalizeOverwrite(int userId, BookmarkSyncOverwriteFinalizeBody body) {
        if (body == null) {
            throw new CustomException("覆盖完成请求不能为空");
        }
        validatePairParameters(body.getPairId(), body.getProfileUuid());
        String confirmationId = normalizeRequiredOperationId(body.getConfirmationId());
        String finalizeOperationId = normalizeRequiredOperationId(body.getFinalizeOperationId());
        loadUserPairsForUpdate(userId);
        BookmarkSyncPairPo pair = loadPair(userId, body.getPairId(), body.getProfileUuid());
        BookmarkSyncOverwriteReceiptVo receipt = findOverwriteReceipt(pair, confirmationId);
        if (receipt == null) {
            throw new CustomException("首次同步确认记录不存在或已失效");
        }
        if (!BookmarkSyncOverwriteDirection.KEEP_APP.equals(receipt.getDirection())) {
            throw new CustomException("当前首次同步不需要 Chrome 写入完成确认");
        }
        if (receipt.getFinalizeOperationId() != null) {
            if (Objects.equals(receipt.getFinalizeOperationId(), finalizeOperationId)) {
                return new BookmarkSyncOverwriteFinalizeVo(finalizeOperationId, receipt.getRevision(), receipt.getTree(),
                        true);
            }
            throw new CustomException("首次同步完成操作已变化，请重试");
        }

        Bookmark root = bookmarkDao.selectForUpdate(userId, pair.getAppRootBookmarkId());
        requireOverwriteRoot(root);
        String rootPath = root.getPath() + "." + root.getBookmarkId();
        ApplicationSnapshot current = new ApplicationSnapshot(root, rootPath,
                bookmarkDao.getSubtreeByPathForUpdate(userId, rootPath));
        String currentAppRevision = calculateApplicationRevision(
                buildProjection(current, new SyncMappingContext(), current.rootPath()));
        if (!Objects.equals(receipt.getRevision(), currentAppRevision)) {
            throw new CustomException("应用书签在首次同步确认后发生变化，请重新预览并确认");
        }
        SyncMappingContext mappings = loadSyncMappingsForUpdate(pair.getPairId());
        BookmarkSyncApplyBody applyBody = new BookmarkSyncApplyBody();
        applyBody.setPairId(pair.getPairId());
        applyBody.setProfileUuid(pair.getProfileUuid());
        applyBody.setRevision(receipt.getRevision());
        applyBody.setOperationId(finalizeOperationId);
        applyBody.setTree(body.getTree());
        DesiredTree desired = validateDesiredTree(applyBody, current, mappings, pair);
        validateFinalizedTree(receipt.getTree(), desired.nodes());
        ensureOverwriteMappings(new ApplyContext(userId, pair.getPairId(), current, mappings), desired.nodes());
        List<BookmarkSyncNodeVo> tree = buildAppliedProjection(desired.nodes());
        receipt.setFinalizeOperationId(finalizeOperationId);
        receipt.setTree(tree);
        receipt.setAcceptedAt(System.currentTimeMillis());
        recordOverwriteReceipt(pair, finalizeOperationId, receipt);
        return new BookmarkSyncOverwriteFinalizeVo(finalizeOperationId, receipt.getRevision(), tree, false);
    }

    @Override
    public BookmarkSyncStateVo getState(int userId, String pairId, String profileUuid) {
        return getState(userId, pairId, profileUuid, null);
    }

    @Override
    public BookmarkSyncStateVo getState(int userId, String pairId, String profileUuid, String operationId) {
        String requestedOperationId = normalizeOptionalOperationId(operationId);
        BookmarkSyncPairPo pair = requirePair(userId, pairId, profileUuid);
        Bookmark root = bookmarkDao.selectByUserAndId(userId, pair.getAppRootBookmarkId());
        if (root == null || !isFolder(root)) {
            throw new CustomException("应用同步目录不存在或无权访问");
        }
        ApplicationSnapshot snapshot = loadApplicationSnapshot(root);
        SyncMappingContext mappings = loadSyncMappings(pair.getPairId());
        return buildState(snapshot, mappings, pair, requestedOperationId);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public BookmarkSyncApplyVo apply(int userId, BookmarkSyncApplyBody body) {
        if (body == null) {
            throw new CustomException("同步请求不能为空");
        }
        validatePairParameters(body.getPairId(), body.getProfileUuid());
        String operationId = normalizeRequiredOperationId(body.getOperationId());
        List<BookmarkSyncPairPo> profilePairs = loadProfilePairsForUpdate(userId, body.getProfileUuid());
        BookmarkSyncPairPo pair = loadPair(userId, body.getPairId(), body.getProfileUuid());
        appendPair(profilePairs, pair);

        BookmarkSyncAcceptedOperationVo accepted = findAcceptedOperation(pair, operationId);
        if (accepted != null) {
            return new BookmarkSyncApplyVo(accepted.getOperationId(), accepted.getRevision(), accepted.getTree(), true);
        }

        Map<Integer, Bookmark> profileRoots = lockProfileRoots(userId, profilePairs, pair.getAppRootBookmarkId());
        Bookmark root = profileRoots.get(pair.getAppRootBookmarkId());
        if (root == null || !isFolder(root)) {
            throw new CustomException("应用同步目录不存在或无权访问");
        }
        validateApplicationScope(pair, root, profilePairs, profileRoots);
        // 锁后必须使用当前读，避免事务开始时的快照让已提交的应用编辑绕过修订号检查。
        String rootPath = root.getPath() + "." + root.getBookmarkId();
        ApplicationSnapshot current = new ApplicationSnapshot(root, rootPath,
                bookmarkDao.getSubtreeByPathForUpdate(userId, rootPath));
        SyncMappingContext mappings = loadSyncMappingsForUpdate(pair.getPairId());
        String currentRevision = calculateRevision(buildProjection(current, mappings, current.rootPath()));
        if (!Objects.equals(currentRevision, body.getRevision())) {
            throw new CustomException("应用书签已在其他位置更新，请重新同步");
        }

        DesiredTree desired = validateDesiredTree(body, current, mappings, pair);
        ApplyContext context = new ApplyContext(userId, pair.getPairId(), current, mappings);
        deleteStaleMappings(context);
        applyChildren(context, current.rootPath(), desired.nodes());
        deleteObsoleteNodes(context, desired.existingAppIds());

        List<BookmarkSyncNodeVo> tree = buildAppliedProjection(desired.nodes());
        String revision = calculateRevision(tree);
        recordAcceptedOperation(pair, operationId, revision, tree);
        if (context.applicationWritten) {
            userApi.versionPlus(userId);
        }
        return new BookmarkSyncApplyVo(operationId, revision, tree, false);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void unpair(int userId, BookmarkSyncUnpairBody body) {
        if (body == null) {
            throw new CustomException("解除同步请求不能为空");
        }
        validatePairParameters(body.getPairId(), body.getProfileUuid());
        // 与配对注册、范围校验使用同一配置文件注册表锁，避免解除过程中并发重建旧绑定。
        loadProfilePairsForUpdate(userId, body.getProfileUuid());
        BookmarkSyncPairPo pair = pairDao.selectByPairId(body.getPairId());
        if (pair == null) {
            return;
        }
        validatePairBinding(pair, userId, body.getProfileUuid(), body.getChromeRootId(),
                body.getAppRootBookmarkId());
        if (pairDao.deleteById(pair.getId()) != 1) {
            // 并发请求已经删除同一目录对时，重放仍应成功。
            BookmarkSyncPairPo remaining = pairDao.selectByPairId(body.getPairId());
            if (remaining != null) {
                throw new CustomException("解除同步目录对失败，请重试");
            }
        }
    }

    private List<BookmarkSyncPairPo> loadUserPairs(int userId) {
        List<BookmarkSyncPairPo> pairs = pairDao.selectByUser(userId);
        return pairs == null ? new ArrayList<>() : new ArrayList<>(pairs);
    }

    private List<BookmarkSyncPairPo> loadUserPairsForUpdate(int userId) {
        List<BookmarkSyncPairPo> pairs = pairDao.selectByUserForUpdate(userId);
        return pairs == null ? new ArrayList<>() : new ArrayList<>(pairs);
    }

    private BookmarkSyncPairPo findPair(List<BookmarkSyncPairPo> pairs, String pairId) {
        return pairs.stream().filter(item -> Objects.equals(item.getPairId(), pairId)).findFirst().orElse(null);
    }

    private List<BookmarkSyncPairPo> filterProfilePairs(List<BookmarkSyncPairPo> pairs, String profileUuid) {
        List<BookmarkSyncPairPo> result = new ArrayList<>();
        for (BookmarkSyncPairPo pair : pairs) {
            if (Objects.equals(pair.getProfileUuid(), profileUuid)) {
                result.add(pair);
            }
        }
        return result;
    }

    private Map<Integer, Bookmark> loadPairRoots(int userId, List<BookmarkSyncPairPo> pairs, Bookmark selectedRoot) {
        Map<Integer, Bookmark> result = new HashMap<>();
        result.put(selectedRoot.getBookmarkId(), selectedRoot);
        for (BookmarkSyncPairPo pair : pairs) {
            if (pair.getAppRootBookmarkId() == null || result.containsKey(pair.getAppRootBookmarkId())) {
                continue;
            }
            Bookmark root = bookmarkDao.selectByUserAndId(userId, pair.getAppRootBookmarkId());
            if (root != null) {
                result.put(root.getBookmarkId(), root);
            }
        }
        return result;
    }

    private void requireOverwriteRoot(Bookmark root) {
        if (root == null) {
            throw new CustomException("应用同步目录不存在或无权访问");
        }
        if (!Objects.equals(Bookmark.FOLDER_TYPE, root.getType())) {
            throw new CustomException("所选应用书签不是目录");
        }
    }

    private void validateReplacementReference(List<BookmarkSyncPairPo> pairs, OverwriteInput input) {
        if (input.replacementPairId() == null) {
            return;
        }
        if (Objects.equals(input.replacementPairId(), input.pairId())) {
            throw new CustomException("新配对不能复用待替换配对 id");
        }
        BookmarkSyncPairPo replacement = findPair(pairs, input.replacementPairId());
        if (replacement != null && !Objects.equals(replacement.getProfileUuid(), input.profileUuid())) {
            throw new CustomException("待替换配对与当前 Chrome 配置文件不匹配");
        }
    }

    private void validateOverwriteRegistration(Bookmark selectedRoot, OverwriteInput input,
            List<BookmarkSyncPairPo> pairs, Map<Integer, Bookmark> roots) {
        String selectedPath = fullPath(selectedRoot);
        for (BookmarkSyncPairPo pair : pairs) {
            if (Objects.equals(pair.getPairId(), input.pairId())
                    || Objects.equals(pair.getPairId(), input.replacementPairId())) {
                continue;
            }
            if (!Objects.equals(pair.getProfileUuid(), input.profileUuid())) {
                continue;
            }
            if (Objects.equals(pair.getChromeRootId(), input.chromeRootId())) {
                throw new CustomException("该 Chrome 目录已建立同步配对");
            }
            Bookmark otherRoot = roots.get(pair.getAppRootBookmarkId());
            if (otherRoot != null && pathsOverlap(selectedPath, fullPath(otherRoot))) {
                throw new CustomException("同步目录范围重叠，请先移开重叠目录");
            }
        }
    }

    private List<BookmarkSyncAffectedProfileVo> affectedProfiles(String excludePairId, String replacementPairId,
            Bookmark selectedRoot, List<BookmarkSyncPairPo> pairs, Map<Integer, Bookmark> roots) {
        String selectedPath = fullPath(selectedRoot);
        List<BookmarkSyncAffectedProfileVo> result = new ArrayList<>();
        for (BookmarkSyncPairPo pair : pairs) {
            if (Objects.equals(pair.getPairId(), excludePairId)
                    || Objects.equals(pair.getPairId(), replacementPairId)) {
                continue;
            }
            Bookmark otherRoot = roots.get(pair.getAppRootBookmarkId());
            if (otherRoot != null && pathsOverlap(selectedPath, fullPath(otherRoot))) {
                result.add(new BookmarkSyncAffectedProfileVo(pair.getProfileUuid(), pair.getPairId(),
                        pair.getAppRootBookmarkId()));
            }
        }
        result.sort(Comparator.comparing(BookmarkSyncAffectedProfileVo::getProfileUuid)
                .thenComparing(BookmarkSyncAffectedProfileVo::getPairId));
        return result;
    }

    private BookmarkSyncOverwritePreviewVo buildOverwritePreview(int userId, OverwriteInput input, Bookmark root,
            ApplicationSnapshot snapshot, SyncMappingContext mappings, List<BookmarkSyncPairPo> pairs,
            Map<Integer, Bookmark> pairRoots) {
        List<BookmarkSyncNodeVo> appTree = buildProjection(snapshot, mappings, snapshot.rootPath());
        String appRevision = calculateApplicationRevision(appTree);
        List<BookmarkSyncAffectedProfileVo> affected = affectedProfiles(input.pairId(), input.replacementPairId(),
                root, pairs, pairRoots);
        OverwritePlan plan = buildOverwritePlan(input.direction(), appTree, input.chromeTree());
        String fingerprint = calculateOverwriteFingerprint(userId, input, root, appRevision, affected);
        return new BookmarkSyncOverwritePreviewVo(input.pairId(), input.direction(), fingerprint, appRevision,
                plan.deletedCount(), affected, plan.tree());
    }

    private OverwritePlan buildOverwritePlan(String direction, List<BookmarkSyncNodeVo> appTree,
            List<BookmarkSyncNodeBody> chromeTree) {
        List<BookmarkSyncNodeVo> chromeNodes = toBookmarkSyncNodes(chromeTree);
        Set<Integer> matchedAppIds = new HashSet<>();
        Set<String> matchedChromeIds = new HashSet<>();
        List<BookmarkSyncNodeVo> tree;
        if (BookmarkSyncOverwriteDirection.KEEP_APP.equals(direction)) {
            tree = matchOverwriteNodes(appTree, chromeNodes, true, matchedAppIds, matchedChromeIds);
        } else if (BookmarkSyncOverwriteDirection.KEEP_BROWSER.equals(direction)) {
            tree = matchOverwriteNodes(chromeNodes, appTree, false, matchedAppIds, matchedChromeIds);
        } else {
            throw new CustomException("覆盖方向不正确");
        }
        int deletedCount = 0;
        if (BookmarkSyncOverwriteDirection.KEEP_BROWSER.equals(direction)) {
            for (BookmarkSyncNodeVo node : flattenSyncNodes(appTree)) {
                if (node.getAppId() != null && !matchedAppIds.contains(node.getAppId())) {
                    deletedCount++;
                }
            }
        } else {
            for (BookmarkSyncNodeVo node : flattenSyncNodes(chromeNodes)) {
                if (node.getChromeId() != null && !matchedChromeIds.contains(node.getChromeId())) {
                    deletedCount++;
                }
            }
        }
        return new OverwritePlan(tree, deletedCount);
    }

    private List<BookmarkSyncNodeVo> matchOverwriteNodes(List<BookmarkSyncNodeVo> source,
            List<BookmarkSyncNodeVo> destination, boolean sourceIsApp, Set<Integer> matchedAppIds,
            Set<String> matchedChromeIds) {
        List<BookmarkSyncNodeVo> available = new ArrayList<>(destination);
        List<BookmarkSyncNodeVo> result = new ArrayList<>(source.size());
        for (BookmarkSyncNodeVo sourceNode : source) {
            BookmarkSyncNodeVo matched = null;
            String key = overwriteMatchKey(sourceNode);
            for (int i = 0; i < available.size(); i++) {
                if (Objects.equals(key, overwriteMatchKey(available.get(i)))) {
                    matched = available.remove(i);
                    break;
                }
            }
            BookmarkSyncNodeVo output = new BookmarkSyncNodeVo();
            output.setTitle(sourceNode.getTitle());
            output.setUrl(sourceNode.getUrl());
            if (sourceIsApp) {
                output.setAppId(sourceNode.getAppId());
                if (matched != null) {
                    output.setChromeId(matched.getChromeId());
                    if (matched.getChromeId() != null) {
                        matchedChromeIds.add(matched.getChromeId());
                    }
                }
            } else {
                output.setChromeId(sourceNode.getChromeId());
                if (matched != null) {
                    output.setAppId(matched.getAppId());
                    if (matched.getAppId() != null) {
                        matchedAppIds.add(matched.getAppId());
                    }
                }
            }
            if (sourceNode.getUrl() == null) {
                List<BookmarkSyncNodeVo> sourceChildren = sourceNode.getChildren() == null ? List.of()
                        : sourceNode.getChildren();
                List<BookmarkSyncNodeVo> destinationChildren = matched == null || matched.getChildren() == null
                        ? List.of() : matched.getChildren();
                output.setChildren(matchOverwriteNodes(sourceChildren, destinationChildren, sourceIsApp,
                        matchedAppIds, matchedChromeIds));
            }
            result.add(output);
        }
        return result;
    }

    private String overwriteMatchKey(BookmarkSyncNodeVo node) {
        if (node.getUrl() == null) {
            return "folder:" + node.getTitle();
        }
        return "bookmark:" + node.getTitle() + "\u0000" + canonicalOverwriteUrl(node.getUrl());
    }

    private String canonicalOverwriteUrl(String value) {
        try {
            URI uri = new URI(value).normalize();
            if (uri.getScheme() == null || uri.getHost() == null) {
                return value;
            }
            String scheme = uri.getScheme().toLowerCase();
            String host = uri.getHost().toLowerCase();
            String path = uri.getRawPath() == null || uri.getRawPath().isEmpty() ? "/" : uri.getRawPath();
            StringBuilder result = new StringBuilder(scheme).append("://");
            if (uri.getRawUserInfo() != null) {
                result.append(uri.getRawUserInfo()).append('@');
            }
            result.append(host);
            if (uri.getPort() >= 0) {
                result.append(':').append(uri.getPort());
            }
            result.append(path);
            if (uri.getRawQuery() != null) {
                result.append('?').append(uri.getRawQuery());
            }
            if (uri.getRawFragment() != null) {
                result.append('#').append(uri.getRawFragment());
            }
            return result.toString();
        } catch (URISyntaxException e) {
            return value;
        }
    }

    private List<BookmarkSyncNodeVo> toBookmarkSyncNodes(List<BookmarkSyncNodeBody> nodes) {
        if (nodes == null) {
            return List.of();
        }
        List<BookmarkSyncNodeVo> result = new ArrayList<>();
        for (BookmarkSyncNodeBody node : nodes) {
            BookmarkSyncNodeVo value = new BookmarkSyncNodeVo();
            value.setChromeId(node.getId());
            value.setTitle(node.getTitle());
            value.setUrl(node.getUrl());
            if (node.getUrl() == null) {
                value.setChildren(toBookmarkSyncNodes(node.getChildren()));
            }
            result.add(value);
        }
        return result;
    }

    private List<BookmarkSyncNodeVo> flattenSyncNodes(List<BookmarkSyncNodeVo> nodes) {
        List<BookmarkSyncNodeVo> result = new ArrayList<>();
        if (nodes == null) {
            return result;
        }
        for (BookmarkSyncNodeVo node : nodes) {
            result.add(node);
            result.addAll(flattenSyncNodes(node.getChildren()));
        }
        return result;
    }

    private String calculateOverwriteFingerprint(int userId, OverwriteInput input, Bookmark root,
            String appRevision, List<BookmarkSyncAffectedProfileVo> affected) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            updateFingerprintString(digest, "bookmark-sync-overwrite-v1");
            updateRevisionInt(digest, userId);
            updateFingerprintString(digest, input.pairId());
            updateFingerprintString(digest, input.replacementPairId());
            updateFingerprintString(digest, input.profileUuid());
            updateFingerprintString(digest, input.chromeRootId());
            updateFingerprintString(digest, input.chromeRootTitle());
            updateFingerprintString(digest, input.chromeRootParentId());
            updateRevisionInt(digest, input.appRootBookmarkId());
            updateFingerprintString(digest, fullPath(root));
            updateFingerprintString(digest, root.getName());
            updateFingerprintString(digest, input.direction());
            updateFingerprintString(digest, appRevision);
            updateFingerprintChromeNodes(digest, input.chromeTree());
            updateRevisionInt(digest, affected.size());
            for (BookmarkSyncAffectedProfileVo item : affected) {
                updateFingerprintString(digest, item.getProfileUuid());
                updateFingerprintString(digest, item.getPairId());
                updateRevisionInt(digest, item.getAppRootBookmarkId());
            }
            return HexFormat.of().formatHex(digest.digest());
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("当前 JVM 不支持 SHA-256", e);
        }
    }

    private void updateFingerprintChromeNodes(MessageDigest digest, List<BookmarkSyncNodeBody> nodes) {
        if (nodes == null) {
            updateRevisionInt(digest, -1);
            return;
        }
        updateRevisionInt(digest, nodes.size());
        for (BookmarkSyncNodeBody node : nodes) {
            updateFingerprintString(digest, node.getId());
            updateFingerprintString(digest, node.getTitle());
            updateFingerprintString(digest, node.getUrl());
            updateFingerprintChromeNodes(digest, node.getChildren());
        }
    }

    private void updateFingerprintString(MessageDigest digest, String value) {
        if (value == null) {
            updateRevisionInt(digest, -1);
            return;
        }
        byte[] bytes = value.getBytes(StandardCharsets.UTF_8);
        updateRevisionInt(digest, bytes.length);
        digest.update(bytes);
    }

    private BookmarkSyncPairPo createOverwritePair(int userId, OverwriteInput input) {
        long now = System.currentTimeMillis();
        BookmarkSyncPairPo pair = new BookmarkSyncPairPo();
        pair.setPairId(input.pairId());
        pair.setUserId(userId);
        pair.setProfileUuid(input.profileUuid());
        pair.setChromeRootId(input.chromeRootId());
        pair.setAppRootBookmarkId(input.appRootBookmarkId());
        pair.setCreateTime(now);
        pair.setUpdateTime(now);
        pairDao.insert(pair);
        return pair;
    }

    private BookmarkSyncApplyBody overwriteApplyBody(String pairId, String profileUuid, String revision,
            String operationId, List<BookmarkSyncNodeVo> tree) {
        BookmarkSyncApplyBody body = new BookmarkSyncApplyBody();
        body.setPairId(pairId);
        body.setProfileUuid(profileUuid);
        body.setRevision(revision);
        body.setOperationId(operationId);
        body.setTree(toApplyNodes(tree));
        return body;
    }

    private List<BookmarkSyncApplyNodeBody> toApplyNodes(List<BookmarkSyncNodeVo> nodes) {
        List<BookmarkSyncApplyNodeBody> result = new ArrayList<>();
        if (nodes == null) {
            return result;
        }
        for (BookmarkSyncNodeVo node : nodes) {
            BookmarkSyncApplyNodeBody value = new BookmarkSyncApplyNodeBody();
            value.setAppId(node.getAppId());
            value.setChromeId(node.getChromeId());
            value.setTitle(node.getTitle());
            value.setUrl(node.getUrl());
            if (node.getUrl() == null) {
                value.setChildren(toApplyNodes(node.getChildren()));
            }
            result.add(value);
        }
        return result;
    }

    private void ensureOverwriteMappings(ApplyContext context, List<ResolvedNode> nodes) {
        for (ResolvedNode node : nodes) {
            if (node.effectiveChromeId != null) {
                ensureMapping(context, node);
            }
            ensureOverwriteMappings(context, node.children);
        }
    }

    private void validateFinalizedTree(List<BookmarkSyncNodeVo> accepted, List<ResolvedNode> submitted) {
        if (accepted == null || accepted.size() != submitted.size()) {
            throw new CustomException("首次同步完成结果与确认预览不一致");
        }
        for (int i = 0; i < accepted.size(); i++) {
            BookmarkSyncNodeVo expected = accepted.get(i);
            ResolvedNode actual = submitted.get(i);
            if (!Objects.equals(expected.getAppId(), actual.appId)
                    || !Objects.equals(expected.getTitle(), actual.body.getTitle())
                    || !Objects.equals(expected.getUrl(), actual.body.getUrl())
                    || actual.effectiveChromeId == null
                    || !Objects.equals(actual.body.getChromeId(), actual.effectiveChromeId)) {
                throw new CustomException("首次同步完成结果与确认预览不一致");
            }
            validateFinalizedTree(expected.getChildren() == null ? List.of() : expected.getChildren(), actual.children);
        }
    }

    private void recordOverwriteReceipt(BookmarkSyncPairPo pair, String operationId, String direction,
            String fingerprint, List<BookmarkSyncNodeBody> chromeTree, String revision, int deletedCount,
            List<BookmarkSyncAffectedProfileVo> affected, List<BookmarkSyncNodeVo> tree) {
        BookmarkSyncOverwriteReceiptVo receipt = new BookmarkSyncOverwriteReceiptVo(operationId, null, pair.getPairId(),
                direction, fingerprint, calculateChromeTreeHash(chromeTree), revision, deletedCount, affected, tree,
                System.currentTimeMillis());
        recordOverwriteReceipt(pair, operationId, receipt);
    }

    private boolean matchesOverwriteReceipt(BookmarkSyncOverwriteReceiptVo receipt,
            BookmarkSyncOverwriteConfirmBody body) {
        return Objects.equals(receipt.getPairId(), body.getPairId())
                && Objects.equals(receipt.getDirection(), body.getDirection())
                && Objects.equals(receipt.getFingerprint(), body.getFingerprint())
                && Objects.equals(receipt.getChromeTreeHash(), calculateChromeTreeHash(body.getChromeTree()));
    }

    private void recordOverwriteReceipt(BookmarkSyncPairPo pair, String operationId,
            BookmarkSyncOverwriteReceiptVo receipt) {
        String result = JsonUtil.obj2String(receipt);
        long now = System.currentTimeMillis();
        if (result == null || pairDao.updateAcceptedOperation(pair.getPairId(), operationId, now, result, now) != 1) {
            throw new CustomException("保存首次同步确认结果失败，请重试");
        }
        pair.setLastOperationId(operationId);
        pair.setLastOperationAcceptedAt(now);
        pair.setLastOperationResult(result);
        pair.setUpdateTime(now);
    }

    private BookmarkSyncOverwriteReceiptVo findOverwriteReceipt(BookmarkSyncPairPo pair, String confirmationId) {
        if (pair.getLastOperationResult() == null || pair.getLastOperationResult().isBlank()) {
            return null;
        }
        BookmarkSyncOverwriteReceiptVo receipt = JsonUtil.string2Obj(pair.getLastOperationResult(),
                BookmarkSyncOverwriteReceiptVo.class);
        if (receipt == null || !Objects.equals(confirmationId, receipt.getConfirmationId())
                || receipt.getTree() == null || receipt.getRevision() == null) {
            return null;
        }
        return receipt;
    }

    private record OverwriteInput(String pairId, String replacementPairId, String profileUuid,
            String chromeRootId, String chromeRootTitle, String chromeRootParentId,
            Integer appRootBookmarkId, String direction, List<BookmarkSyncNodeBody> chromeTree) {
    }

    private record OverwritePlan(List<BookmarkSyncNodeVo> tree, int deletedCount) {
    }

    private boolean isPendingApplicationOverwrite(BookmarkSyncPairPo pair) {
        if (pair.getLastOperationResult() == null || pair.getLastOperationResult().isBlank()) {
            return false;
        }
        BookmarkSyncOverwriteReceiptVo receipt = JsonUtil.string2Obj(pair.getLastOperationResult(),
                BookmarkSyncOverwriteReceiptVo.class);
        return receipt != null && BookmarkSyncOverwriteDirection.KEEP_APP.equals(receipt.getDirection())
                && receipt.getFinalizeOperationId() == null;
    }

    private void clearOverwriteMappings(String pairId) {
        List<BookmarkSyncItemPo> items = itemDao.selectByPairIdForUpdate(pairId);
        if (items == null) {
            return;
        }
        for (BookmarkSyncItemPo item : items) {
            if (item.getId() != null) {
                itemDao.deleteById(item.getId());
            }
        }
    }

    private BookmarkSyncPairPo requirePair(int userId, String pairId, String profileUuid) {
        validatePairParameters(pairId, profileUuid);
        return loadPair(userId, pairId, profileUuid);
    }

    private void validatePairParameters(String pairId, String profileUuid) {
        if (pairId == null || !UUID_PATTERN.matcher(pairId).matches()
                || profileUuid == null || !UUID_PATTERN.matcher(profileUuid).matches()) {
            throw new CustomException("同步目录对参数格式不正确");
        }
    }

    private BookmarkSyncPairPo loadPair(int userId, String pairId, String profileUuid) {
        BookmarkSyncPairPo pair = pairDao.selectByPairId(pairId);
        if (pair == null) {
            throw new CustomException("同步目录对不存在");
        }
        if (!Objects.equals(pair.getUserId(), userId) || !Objects.equals(pair.getProfileUuid(), profileUuid)) {
            throw new CustomException("同步目录对与当前账号或 Chrome 配置文件不匹配");
        }
        return pair;
    }

    private List<BookmarkSyncPairPo> loadProfilePairsForUpdate(int userId, String profileUuid) {
        List<BookmarkSyncPairPo> pairs = pairDao.selectByProfileForUpdate(userId, profileUuid);
        return pairs == null ? new ArrayList<>() : new ArrayList<>(pairs);
    }

    private void appendPair(List<BookmarkSyncPairPo> pairs, BookmarkSyncPairPo pair) {
        boolean exists = pairs.stream().anyMatch(item -> Objects.equals(item.getPairId(), pair.getPairId()));
        if (!exists) {
            pairs.add(pair);
        }
    }

    private Map<Integer, Bookmark> lockAllPairRoots(int userId, List<BookmarkSyncPairPo> pairs,
            Integer selectedRootId) {
        Set<Integer> rootIds = new TreeSet<>();
        for (BookmarkSyncPairPo item : pairs) {
            if (item.getAppRootBookmarkId() != null) {
                rootIds.add(item.getAppRootBookmarkId());
            }
        }
        if (selectedRootId != null) {
            rootIds.add(selectedRootId);
        }
        Map<Integer, Bookmark> roots = new HashMap<>();
        for (Integer rootId : rootIds) {
            Bookmark root = bookmarkDao.selectForUpdate(userId, rootId);
            if (root != null) {
                roots.put(rootId, root);
            }
        }
        return roots;
    }

    private Map<Integer, Bookmark> lockProfileRoots(int userId, List<BookmarkSyncPairPo> pairs,
            Integer selectedRootId) {
        Set<Integer> rootIds = new TreeSet<>();
        for (BookmarkSyncPairPo item : pairs) {
            if (item.getAppRootBookmarkId() != null) {
                rootIds.add(item.getAppRootBookmarkId());
            }
        }
        if (selectedRootId != null) {
            rootIds.add(selectedRootId);
        }
        Map<Integer, Bookmark> roots = new HashMap<>();
        for (Integer rootId : rootIds) {
            Bookmark root = bookmarkDao.selectForUpdate(userId, rootId);
            if (root != null) {
                roots.put(rootId, root);
            }
        }
        return roots;
    }

    private void validateApplicationScope(BookmarkSyncPairPo selectedPair, Bookmark selectedRoot,
            List<BookmarkSyncPairPo> pairs, Map<Integer, Bookmark> roots) {
        String selectedPath = fullPath(selectedRoot);
        for (BookmarkSyncPairPo other : pairs) {
            if (selectedPair != null && Objects.equals(selectedPair.getPairId(), other.getPairId())) {
                continue;
            }
            Bookmark otherRoot = roots.get(other.getAppRootBookmarkId());
            if (otherRoot != null && pathsOverlap(selectedPath, fullPath(otherRoot))) {
                throw new CustomException("同步目录范围重叠，请先移开重叠目录");
            }
        }
    }

    private String fullPath(Bookmark bookmark) {
        return bookmark.getPath() + "." + bookmark.getBookmarkId();
    }

    private boolean pathsOverlap(String first, String second) {
        return Objects.equals(first, second)
                || first.startsWith(second + ".")
                || second.startsWith(first + ".");
    }

    private ApplicationSnapshot loadApplicationSnapshot(Bookmark root) {
        String rootPath = root.getPath() + "." + root.getBookmarkId();
        return new ApplicationSnapshot(root, rootPath, bookmarkDao.getSubtreeByPath(root.getUserId(), rootPath));
    }

    private SyncMappingContext loadSyncMappings(String pairId) {
        return loadSyncMappings(itemDao.selectByPairId(pairId));
    }

    private SyncMappingContext loadSyncMappingsForUpdate(String pairId) {
        return loadSyncMappings(itemDao.selectByPairIdForUpdate(pairId));
    }

    private SyncMappingContext loadSyncMappings(List<BookmarkSyncItemPo> items) {
        SyncMappingContext context = new SyncMappingContext();
        if (items == null) {
            return context;
        }
        for (BookmarkSyncItemPo item : items) {
            if (context.appItems.putIfAbsent(item.getAppBookmarkId(), item) != null
                    || context.appToChrome.putIfAbsent(item.getAppBookmarkId(), item.getChromeId()) != null
                    || context.chromeToApp.putIfAbsent(item.getChromeId(), item.getAppBookmarkId()) != null) {
                throw new CustomException("同步条目对应关系异常，请联系管理员");
            }
        }
        return context;
    }

    private BookmarkSyncStateVo buildState(ApplicationSnapshot snapshot, SyncMappingContext mappings,
            BookmarkSyncPairPo pair, String requestedOperationId) {
        List<BookmarkSyncNodeVo> tree = buildProjection(snapshot, mappings, snapshot.rootPath());
        return new BookmarkSyncStateVo(pair.getPairId(), calculateRevision(tree),
                calculateApplicationRevision(tree), tree, findAcceptedOperation(pair, requestedOperationId));
    }

    private String normalizeOptionalOperationId(String operationId) {
        if (operationId == null || operationId.isBlank()) {
            return null;
        }
        return normalizeRequiredOperationId(operationId);
    }

    private String normalizeRequiredOperationId(String operationId) {
        if (operationId == null || operationId.isBlank()) {
            throw new CustomException("同步操作 id 不能为空");
        }
        if (!UUID_PATTERN.matcher(operationId).matches()) {
            throw new CustomException("同步操作 id 格式不正确");
        }
        return operationId;
    }

    private BookmarkSyncAcceptedOperationVo findAcceptedOperation(BookmarkSyncPairPo pair, String operationId) {
        String requestedOperationId = normalizeOptionalOperationId(operationId);
        if (requestedOperationId == null || !Objects.equals(requestedOperationId, pair.getLastOperationId())) {
            return null;
        }
        if (pair.getLastOperationResult() == null || pair.getLastOperationResult().isBlank()) {
            throw new CustomException("同步操作记录异常，请联系管理员");
        }
        BookmarkSyncAcceptedOperationVo accepted = JsonUtil.string2Obj(pair.getLastOperationResult(),
                BookmarkSyncAcceptedOperationVo.class);
        if (accepted == null || !Objects.equals(requestedOperationId, accepted.getOperationId())
                || accepted.getRevision() == null || accepted.getTree() == null) {
            throw new CustomException("同步操作记录异常，请联系管理员");
        }
        return accepted;
    }

    private void recordAcceptedOperation(BookmarkSyncPairPo pair, String operationId, String revision,
            List<BookmarkSyncNodeVo> tree) {
        long now = System.currentTimeMillis();
        BookmarkSyncAcceptedOperationVo accepted = new BookmarkSyncAcceptedOperationVo(operationId, revision, tree, now);
        String result = JsonUtil.obj2String(accepted);
        if (result == null || pairDao.updateAcceptedOperation(pair.getPairId(), operationId, now, result, now) != 1) {
            throw new CustomException("保存同步操作结果失败，请重试");
        }
        pair.setLastOperationId(operationId);
        pair.setLastOperationAcceptedAt(now);
        pair.setLastOperationResult(result);
        pair.setUpdateTime(now);
    }

    private List<BookmarkSyncNodeVo> buildProjection(ApplicationSnapshot snapshot, SyncMappingContext mappings,
            String parentPath) {
        List<Bookmark> children = snapshot.childrenByPath().getOrDefault(parentPath, List.of());
        List<BookmarkSyncNodeVo> result = new ArrayList<>(children.size());
        for (Bookmark bookmark : children) {
            BookmarkSyncNodeVo node = new BookmarkSyncNodeVo();
            node.setAppId(bookmark.getBookmarkId());
            node.setChromeId(mappings.appToChrome.get(bookmark.getBookmarkId()));
            node.setTitle(bookmark.getName());
            if (isFolder(bookmark)) {
                node.setChildren(buildProjection(snapshot, mappings, childPath(parentPath, bookmark)));
            } else {
                node.setUrl(bookmark.getUrl());
            }
            result.add(node);
        }
        return result;
    }

    private String calculateRevision(List<BookmarkSyncNodeVo> tree) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            digest.update("bookmark-sync-v1".getBytes(StandardCharsets.UTF_8));
            updateRevisionNodes(digest, tree);
            return HexFormat.of().formatHex(digest.digest());
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("当前 JVM 不支持 SHA-256", e);
        }
    }

    private String calculateApplicationRevision(List<BookmarkSyncNodeVo> tree) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            digest.update("bookmark-sync-app-v1".getBytes(StandardCharsets.UTF_8));
            updateApplicationRevisionNodes(digest, tree);
            return HexFormat.of().formatHex(digest.digest());
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("当前 JVM 不支持 SHA-256", e);
        }
    }

    private void updateApplicationRevisionNodes(MessageDigest digest, List<BookmarkSyncNodeVo> nodes) {
        if (nodes == null) {
            updateRevisionInt(digest, -1);
            return;
        }
        updateRevisionInt(digest, nodes.size());
        for (BookmarkSyncNodeVo node : nodes) {
            updateRevisionInt(digest, node.getAppId() == null ? 0 : node.getAppId());
            updateRevisionInt(digest, node.getUrl() == null ? 1 : 0);
            updateRevisionString(digest, node.getTitle());
            updateRevisionString(digest, node.getUrl());
            updateApplicationRevisionNodes(digest, node.getChildren());
        }
    }

    private String calculateChromeTreeHash(List<BookmarkSyncNodeBody> nodes) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            digest.update("bookmark-sync-chrome-input-v1".getBytes(StandardCharsets.UTF_8));
            updateFingerprintChromeNodes(digest, nodes);
            return HexFormat.of().formatHex(digest.digest());
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("当前 JVM 不支持 SHA-256", e);
        }
    }

    private void updateRevisionNodes(MessageDigest digest, List<BookmarkSyncNodeVo> nodes) {
        if (nodes == null) {
            updateRevisionInt(digest, -1);
            return;
        }
        updateRevisionInt(digest, nodes.size());
        for (BookmarkSyncNodeVo node : nodes) {
            updateRevisionInt(digest, node.getAppId() == null ? 0 : node.getAppId());
            updateRevisionString(digest, node.getChromeId());
            updateRevisionInt(digest, node.getUrl() == null ? 1 : 0);
            updateRevisionString(digest, node.getTitle());
            updateRevisionString(digest, node.getUrl());
            updateRevisionNodes(digest, node.getChildren());
        }
    }

    private void updateRevisionString(MessageDigest digest, String value) {
        if (value == null) {
            updateRevisionInt(digest, -1);
            return;
        }
        byte[] bytes = value.getBytes(StandardCharsets.UTF_8);
        updateRevisionInt(digest, bytes.length);
        digest.update(bytes);
    }

    private void updateRevisionInt(MessageDigest digest, int value) {
        digest.update((byte) (value >>> 24));
        digest.update((byte) (value >>> 16));
        digest.update((byte) (value >>> 8));
        digest.update((byte) value);
    }

    private DesiredTree validateDesiredTree(BookmarkSyncApplyBody body, ApplicationSnapshot current,
            SyncMappingContext mappings, BookmarkSyncPairPo pair) {
        DesiredValidationContext context = new DesiredValidationContext(current, mappings, pair);
        List<ResolvedNode> nodes = validateApplyNodes(body.getTree(), null, 0, context);
        validateCopyAssociations(body.getCopyAssociations(), context);
        validateMappings(context);
        return new DesiredTree(nodes, context.existingAppIds);
    }

    private List<ResolvedNode> validateApplyNodes(List<BookmarkSyncApplyNodeBody> nodes, ResolvedNode parent, int depth,
            DesiredValidationContext context) {
        if (nodes == null) {
            throw new CustomException("同步子树不能为空");
        }
        if (depth > 100) {
            throw new CustomException("书签目录层级过深，无法保存");
        }
        List<ResolvedNode> result = new ArrayList<>(nodes.size());
        for (BookmarkSyncApplyNodeBody node : nodes) {
            if (node == null) {
                throw new CustomException("同步书签节点不能为空");
            }
            if (++context.nodeCount > MAX_TREE_NODES) {
                throw new CustomException("同步书签数量超过限制");
            }
            if (node.getTitle() == null) {
                throw new CustomException("书签标题不能为空");
            }
            if (node.getTitle().codePointCount(0, node.getTitle().length()) > MAX_NAME_LENGTH) {
                throw new CustomException("书签标题超过数据库长度限制：" + node.getTitle());
            }
            boolean folder = node.getUrl() == null;
            if (!folder && utf8Length(node.getUrl()) > MAX_TEXT_BYTES) {
                throw new CustomException("书签网址超过数据库长度限制：" + node.getTitle());
            }
            if (!folder && node.getChildren() != null && !node.getChildren().isEmpty()) {
                throw new CustomException("书签节点不能包含子节点：" + node.getTitle());
            }
            if (node.getAppId() != null && node.getAppId() <= 0) {
                throw new CustomException("应用书签 id 必须为正数");
            }
            if (node.getAppId() != null && !context.appIds.add(node.getAppId())) {
                throw new CustomException("同步子树存在重复应用书签 id：" + node.getAppId());
            }
            String requestedChromeId = normalizeOptionalId(node.getChromeId(), "Chrome 节点 id");
            if (requestedChromeId != null && !context.requestedChromeIds.add(requestedChromeId)) {
                throw new CustomException("同步子树存在重复 Chrome 节点 id：" + requestedChromeId);
            }

            Bookmark existing = null;
            Integer resolvedAppId = node.getAppId();
            if (resolvedAppId == null && requestedChromeId != null) {
                resolvedAppId = context.mappings.chromeToApp.get(requestedChromeId);
                if (resolvedAppId == null) {
                    BookmarkSyncCopyBody association = context.copyByChromeId.get(requestedChromeId);
                    resolvedAppId = association == null ? null : association.getAppBookmarkId();
                }
            }
            if (resolvedAppId != null) {
                if (!context.resolvedAppIds.add(resolvedAppId)) {
                    throw new CustomException("同步子树存在重复应用书签 id：" + resolvedAppId);
                }
                existing = context.current.byId().get(resolvedAppId);
                if (existing == null) {
                    throw new CustomException("应用书签不在当前同步目录内：" + resolvedAppId);
                }
                if (isFolder(existing) != folder) {
                    throw new CustomException("书签类型与现有应用记录不一致：" + node.getTitle());
                }
                context.existingAppIds.add(resolvedAppId);
            }

            ResolvedNode resolved = new ResolvedNode(node, resolvedAppId, existing, requestedChromeId, parent);
            context.allResolved.add(resolved);
            if (resolvedAppId != null) {
                context.resolvedByAppId.put(resolvedAppId, resolved);
            }
            if (requestedChromeId != null) {
                context.resolvedByChromeId.put(requestedChromeId, resolved);
            }
            if (folder) {
                resolved.children = validateApplyNodes(node.getChildren() == null ? List.of() : node.getChildren(),
                        resolved, depth + 1, context);
            } else if (node.getChildren() != null && !node.getChildren().isEmpty()) {
                throw new CustomException("书签节点不能包含子节点：" + node.getTitle());
            }
            result.add(resolved);
        }
        return result;
    }

    private void validateCopyAssociations(List<BookmarkSyncCopyBody> associations, DesiredValidationContext context) {
        if (associations == null || associations.isEmpty()) {
            return;
        }
        Set<String> chromeIds = new HashSet<>();
        for (BookmarkSyncCopyBody association : associations) {
            if (association == null || association.getAppBookmarkId() == null || association.getChromeId() == null
                    || association.getChromeParentId() == null) {
                throw new CustomException("复制条目对应关系不完整");
            }
            String chromeId = normalizeOptionalId(association.getChromeId(), "Chrome 节点 id");
            String chromeParentId = normalizeOptionalId(association.getChromeParentId(), "Chrome 父目录 id");
            if (chromeId == null || chromeParentId == null || !chromeIds.add(chromeId)
                    || context.copyByAppId.putIfAbsent(association.getAppBookmarkId(), association) != null) {
                throw new CustomException("复制条目对应关系存在重复项");
            }
            if (!context.current.byId().containsKey(association.getAppBookmarkId())) {
                throw new CustomException("复制条目不在当前应用同步目录内");
            }
            ResolvedNode appNode = context.resolvedByAppId.get(association.getAppBookmarkId());
            if (appNode == null) {
                throw new CustomException("复制条目不在本次同步子树内");
            }
            if (appNode.requestedChromeId == null) {
                if (context.requestedChromeIds.contains(chromeId)) {
                    throw new CustomException("复制条目对应关系存在重复项");
                }
                appNode.requestedChromeId = chromeId;
                context.requestedChromeIds.add(chromeId);
                context.resolvedByChromeId.put(chromeId, appNode);
            } else if (!Objects.equals(appNode.requestedChromeId, chromeId)) {
                throw new CustomException("复制条目对应关系与当前书签位置不一致，请重试");
            }
            context.copyByChromeId.put(chromeId, association);
            ResolvedNode chromeNode = context.resolvedByChromeId.get(chromeId);
            if (chromeNode == null) {
                throw new CustomException("复制条目不在当前 Chrome 同步目录内");
            }
            if (isFolder(chromeNode.existing) != (chromeNode.body.getUrl() == null)) {
                throw new CustomException("复制条目类型不一致");
            }
            String expectedParent = chromeNode.parent == null ? context.pair.getChromeRootId()
                    : effectiveChromeId(chromeNode.parent, context.mappings);
            if (expectedParent == null || !Objects.equals(expectedParent, chromeParentId)) {
                throw new CustomException("复制条目不在当前 Chrome 同步目录位置");
            }
        }
    }

    private String effectiveChromeId(ResolvedNode node, SyncMappingContext mappings) {
        if (node == null) {
            return null;
        }
        if (node.requestedChromeId != null) {
            return node.requestedChromeId;
        }
        return node.appId == null ? null : mappings.appToChrome.get(node.appId);
    }

    private void validateMappings(DesiredValidationContext context) {
        Set<String> claimedChromeIds = new HashSet<>();
        for (ResolvedNode node : context.allResolved) {
            if (node == null) {
                continue;
            }
            String existingChromeId = node.appId == null ? null : context.mappings.appToChrome.get(node.appId);
            String effectiveChromeId = existingChromeId != null ? existingChromeId : node.requestedChromeId;
            if (effectiveChromeId != null) {
                Integer mappedAppId = context.mappings.chromeToApp.get(effectiveChromeId);
                if (mappedAppId != null && !Objects.equals(mappedAppId, node.appId)) {
                    throw new CustomException("Chrome 节点已绑定到其他应用书签：" + effectiveChromeId);
                }
                if (!claimedChromeIds.add(effectiveChromeId)) {
                    throw new CustomException("Chrome 节点重复绑定：" + effectiveChromeId);
                }
            }
            node.effectiveChromeId = effectiveChromeId;
        }
    }

    private void applyChildren(ApplyContext context, String parentPath, List<ResolvedNode> nodes) {
        int sort = 1;
        for (ResolvedNode node : nodes) {
            Bookmark bookmark;
            if (node.existing == null) {
                bookmark = insertSyncNode(context, parentPath, sort, node);
            } else {
                bookmark = updateSyncNode(context, node.existing, parentPath, sort, node);
            }
            node.appId = bookmark.getBookmarkId();
            node.effectiveChromeId = ensureMapping(context, node);
            if (!node.children.isEmpty()) {
                applyChildren(context, childPath(parentPath, bookmark), node.children);
            }
            sort++;
        }
    }

    private Bookmark insertSyncNode(ApplyContext context, String parentPath, int sort, ResolvedNode node) {
        long now = System.currentTimeMillis();
        boolean folder = node.body.getUrl() == null;
        Bookmark bookmark = new Bookmark();
        bookmark.setUserId(context.userId);
        bookmark.setPath(parentPath);
        bookmark.setType(folder ? Bookmark.FOLDER_TYPE : Bookmark.BOOKMARK_TYPE);
        bookmark.setName(node.body.getTitle());
        bookmark.setUrl(folder ? "" : node.body.getUrl());
        bookmark.setIcon("");
        bookmark.setSort(sort);
        bookmark.setAddTime(now);
        bookmark.setCreateTime(now);
        bookmark.setSearchKey("");
        pinYinService.changeBookmark(bookmark);
        validateStoredNode(bookmark, parentPath);
        bookmarkDao.insertOne(bookmark);
        if (bookmark.getBookmarkId() == null) {
            throw new CustomException("保存同步节点失败：" + bookmark.getName());
        }
        context.applicationWritten = true;
        return bookmark;
    }

    private Bookmark updateSyncNode(ApplyContext context, Bookmark bookmark, String parentPath, int sort,
            ResolvedNode node) {
        String desiredUrl = node.body.getUrl() == null ? "" : node.body.getUrl();
        boolean fieldsChanged = !Objects.equals(bookmark.getName(), node.body.getTitle())
                || !Objects.equals(bookmark.getUrl(), desiredUrl);
        if (fieldsChanged) {
            bookmark.setName(node.body.getTitle());
            bookmark.setUrl(desiredUrl);
            pinYinService.changeBookmark(bookmark);
            validateStoredNode(bookmark, parentPath);
            bookmarkDao.editBookmark(bookmark);
            context.applicationWritten = true;
        }
        if (!Objects.equals(bookmark.getPath(), parentPath) || !Objects.equals(bookmark.getSort(), sort)) {
            bookmark.setPath(parentPath);
            bookmark.setSort(sort);
            bookmarkDao.updatePathAndSort(context.userId, bookmark.getBookmarkId(), parentPath, sort);
            context.applicationWritten = true;
        }
        return bookmark;
    }

    private String ensureMapping(ApplyContext context, ResolvedNode node) {
        if (node.appId == null || node.effectiveChromeId == null) {
            return node.effectiveChromeId;
        }
        String existing = context.mappings.appToChrome.get(node.appId);
        if (existing != null) {
            node.effectiveChromeId = existing;
            return existing;
        }
        Integer mappedAppId = context.mappings.chromeToApp.get(node.effectiveChromeId);
        if (mappedAppId != null) {
            if (!Objects.equals(mappedAppId, node.appId)) {
                throw new CustomException("Chrome 节点已绑定到其他应用书签：" + node.effectiveChromeId);
            }
            return node.effectiveChromeId;
        }
        BookmarkSyncItemPo item = new BookmarkSyncItemPo();
        item.setPairId(context.pairId);
        item.setAppBookmarkId(node.appId);
        item.setChromeId(node.effectiveChromeId);
        item.setCreateTime(System.currentTimeMillis());
        itemDao.insert(item);
        context.mappings.appItems.put(node.appId, item);
        context.mappings.appToChrome.put(node.appId, node.effectiveChromeId);
        context.mappings.chromeToApp.put(node.effectiveChromeId, node.appId);
        return node.effectiveChromeId;
    }

    private void deleteObsoleteNodes(ApplyContext context, Set<Integer> desiredAppIds) {
        List<Integer> obsoleteIds = new ArrayList<>();
        for (Integer appId : context.current.byId().keySet()) {
            if (!desiredAppIds.contains(appId)) {
                obsoleteIds.add(appId);
            }
        }
        if (obsoleteIds.isEmpty()) {
            return;
        }
        bookmarkDao.deleteUserBookmark(context.userId, obsoleteIds);
        context.applicationWritten = true;
        for (Integer appId : obsoleteIds) {
            removeMapping(context.mappings, appId);
        }
    }

    /**
     * 应用侧节点移出当前配对根后，删除原配对中残留的对应关系，但保留节点本身。
     */
    private void deleteStaleMappings(ApplyContext context) {
        List<Integer> staleAppIds = new ArrayList<>();
        for (Integer appId : context.mappings.appItems.keySet()) {
            if (!context.current.byId().containsKey(appId)) {
                staleAppIds.add(appId);
            }
        }
        for (Integer appId : staleAppIds) {
            removeMapping(context.mappings, appId);
        }
    }

    private void removeMapping(SyncMappingContext mappings, Integer appId) {
        BookmarkSyncItemPo item = mappings.appItems.remove(appId);
        String chromeId = mappings.appToChrome.remove(appId);
        if (chromeId != null && Objects.equals(mappings.chromeToApp.get(chromeId), appId)) {
            mappings.chromeToApp.remove(chromeId);
        }
        if (item != null && item.getId() != null) {
            itemDao.deleteById(item.getId());
        }
    }

    private List<BookmarkSyncNodeVo> buildAppliedProjection(List<ResolvedNode> nodes) {
        List<BookmarkSyncNodeVo> result = new ArrayList<>(nodes.size());
        for (ResolvedNode node : nodes) {
            BookmarkSyncNodeVo vo = new BookmarkSyncNodeVo();
            vo.setAppId(node.appId);
            vo.setChromeId(node.effectiveChromeId);
            vo.setTitle(node.body.getTitle());
            if (node.body.getUrl() == null) {
                vo.setChildren(buildAppliedProjection(node.children));
            } else {
                vo.setUrl(node.body.getUrl());
            }
            result.add(vo);
        }
        return result;
    }

    private String normalizeOptionalId(String value, String fieldName) {
        if (value == null) {
            return null;
        }
        if (value.isBlank() || value.length() > 255) {
            throw new CustomException(fieldName + "格式不正确");
        }
        return value;
    }

    private static final class ApplicationSnapshot {
        private final String rootPath;
        private final Map<Integer, Bookmark> byId = new HashMap<>();
        private final Map<String, List<Bookmark>> childrenByPath = new HashMap<>();

        private ApplicationSnapshot(Bookmark root, String rootPath, List<Bookmark> descendants) {
            this.rootPath = rootPath;
            if (descendants == null) {
                descendants = List.of();
            }
            Set<Integer> visited = new HashSet<>();
            for (Bookmark bookmark : descendants) {
                if (bookmark == null || bookmark.getBookmarkId() == null) {
                    throw new CustomException("应用书签树数据异常");
                }
                if (!Objects.equals(bookmark.getUserId(), root.getUserId())
                        || bookmark.getPath() == null
                        || !(Objects.equals(bookmark.getPath(), rootPath)
                        || bookmark.getPath().startsWith(rootPath + "."))) {
                    throw new CustomException("应用书签树数据异常");
                }
                if (!visited.add(bookmark.getBookmarkId()) || byId.putIfAbsent(bookmark.getBookmarkId(), bookmark) != null) {
                    throw new CustomException("应用书签树存在重复节点");
                }
                childrenByPath.computeIfAbsent(bookmark.getPath(), key -> new ArrayList<>()).add(bookmark);
            }
            childrenByPath.values().forEach(children -> children.sort(BookmarkSyncServiceImpl::compareBookmark));
            Set<Integer> reachable = new HashSet<>();
            visitSnapshotChildren(rootPath, reachable);
            if (reachable.size() != descendants.size()) {
                throw new CustomException("应用书签树数据异常");
            }
        }

        private void visitSnapshotChildren(String parentPath, Set<Integer> reachable) {
            for (Bookmark bookmark : childrenByPath.getOrDefault(parentPath, List.of())) {
                if (!reachable.add(bookmark.getBookmarkId())) {
                    throw new CustomException("应用书签树存在循环引用");
                }
                if (isFolder(bookmark)) {
                    visitSnapshotChildren(childPath(parentPath, bookmark), reachable);
                } else if (!childrenByPath.getOrDefault(childPath(parentPath, bookmark), List.of()).isEmpty()) {
                    throw new CustomException("应用书签树数据异常");
                }
            }
        }

        private String rootPath() {
            return rootPath;
        }

        private Map<Integer, Bookmark> byId() {
            return byId;
        }

        private Map<String, List<Bookmark>> childrenByPath() {
            return childrenByPath;
        }
    }

    private static final class SyncMappingContext {
        private final Map<Integer, BookmarkSyncItemPo> appItems = new HashMap<>();
        private final Map<Integer, String> appToChrome = new HashMap<>();
        private final Map<String, Integer> chromeToApp = new HashMap<>();
    }

    private static final class DesiredValidationContext {
        private final ApplicationSnapshot current;
        private final SyncMappingContext mappings;
        private final BookmarkSyncPairPo pair;
        private final Set<Integer> appIds = new HashSet<>();
        private final Set<String> requestedChromeIds = new HashSet<>();
        private final Set<Integer> resolvedAppIds = new HashSet<>();
        private final Set<Integer> existingAppIds = new HashSet<>();
        private final Map<Integer, ResolvedNode> resolvedByAppId = new HashMap<>();
        private final Map<String, ResolvedNode> resolvedByChromeId = new HashMap<>();
        private final List<ResolvedNode> allResolved = new ArrayList<>();
        private final Map<String, BookmarkSyncCopyBody> copyByChromeId = new HashMap<>();
        private final Map<Integer, BookmarkSyncCopyBody> copyByAppId = new HashMap<>();
        private int nodeCount;

        private DesiredValidationContext(ApplicationSnapshot current, SyncMappingContext mappings,
                BookmarkSyncPairPo pair) {
            this.current = current;
            this.mappings = mappings;
            this.pair = pair;
        }
    }

    private static final class ResolvedNode {
        private final BookmarkSyncApplyNodeBody body;
        private Integer appId;
        private final Bookmark existing;
        private String requestedChromeId;
        private String effectiveChromeId;
        private final ResolvedNode parent;
        private List<ResolvedNode> children = List.of();

        private ResolvedNode(BookmarkSyncApplyNodeBody body, Integer appId, Bookmark existing,
                String requestedChromeId, ResolvedNode parent) {
            this.body = body;
            this.appId = appId;
            this.existing = existing;
            this.requestedChromeId = requestedChromeId;
            this.parent = parent;
        }
    }

    private static final class DesiredTree {
        private final List<ResolvedNode> nodes;
        private final Set<Integer> existingAppIds;

        private DesiredTree(List<ResolvedNode> nodes, Set<Integer> existingAppIds) {
            this.nodes = nodes;
            this.existingAppIds = existingAppIds;
        }

        private List<ResolvedNode> nodes() {
            return nodes;
        }

        private Set<Integer> existingAppIds() {
            return existingAppIds;
        }
    }

    private static final class ApplyContext {
        private final int userId;
        private final String pairId;
        private final ApplicationSnapshot current;
        private final SyncMappingContext mappings;
        private boolean applicationWritten;

        private ApplyContext(int userId, String pairId, ApplicationSnapshot current, SyncMappingContext mappings) {
            this.userId = userId;
            this.pairId = pairId;
            this.current = current;
            this.mappings = mappings;
        }
    }

    private ChromeTreeIndex validateChromeTree(BookmarkSyncMergeBody body) {
        return validateChromeTree(body.getChromeRootId(), body.getChromeTree());
    }

    private ChromeTreeIndex validateChromeTree(String chromeRootId, List<BookmarkSyncNodeBody> chromeTree) {
        if (chromeRootId == null || chromeRootId.isBlank()) {
            throw new CustomException("Chrome 根目录 id 不能为空");
        }
        Set<String> ids = new HashSet<>();
        ids.add(chromeRootId);
        Map<String, BookmarkSyncNodeBody> nodes = new HashMap<>();
        Map<String, String> parents = new HashMap<>();
        validateNodes(chromeTree, chromeRootId, ids, nodes, parents, 0);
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

    private void validatePairBinding(BookmarkSyncPairPo pair, int userId, String profileUuid, String chromeRootId,
            int appRootBookmarkId) {
        boolean sameBinding = Objects.equals(pair.getUserId(), userId)
                && Objects.equals(pair.getProfileUuid(), profileUuid)
                && Objects.equals(pair.getChromeRootId(), chromeRootId)
                && Objects.equals(pair.getAppRootBookmarkId(), appRootBookmarkId);
        if (!sameBinding) {
            throw new CustomException("配对标识已绑定到其他目录或账号");
        }
    }

    private void validateNewPairBinding(List<BookmarkSyncPairPo> profilePairs, BookmarkSyncMergeBody body) {
        for (BookmarkSyncPairPo item : profilePairs) {
            if (Objects.equals(item.getChromeRootId(), body.getChromeRootId())) {
                throw new CustomException("该 Chrome 目录已建立同步配对");
            }
            if (Objects.equals(item.getAppRootBookmarkId(), body.getAppRootBookmarkId())) {
                throw new CustomException("该应用目录已在该 Chrome 配置文件建立同步配对");
            }
        }
    }

    private BookmarkSyncPairPo loadOrCreatePair(int userId, BookmarkSyncMergeBody body,
            List<BookmarkSyncPairPo> profilePairs) {
        BookmarkSyncPairPo pair = pairDao.selectByPairId(body.getPairId());
        if (pair != null) {
            validatePairBinding(pair, userId, body.getProfileUuid(), body.getChromeRootId(),
                    body.getAppRootBookmarkId());
            return pair;
        }

        validateNewPairBinding(profilePairs, body);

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
