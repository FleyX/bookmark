package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncItemDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncPairDao;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteConfirmBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwriteFinalizeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncOverwritePreviewBody;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncItemPo;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteConfirmVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwriteFinalizeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncOverwritePreviewVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncStateVo;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.ArrayList;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.lenient;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

/**
 * Chrome 首次同步覆盖服务单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class BookmarkSyncOverwriteServiceImplTest {
    private static final String PAIR_ID = "11111111-1111-4111-8111-111111111111";
    private static final String PROFILE_ID = "22222222-2222-4222-8222-222222222222";
    private static final String OTHER_PROFILE_ID = "33333333-3333-4333-8333-333333333333";
    private static final String OTHER_PAIR_ID = "44444444-4444-4444-8444-444444444444";
    private static final String OPERATION_ID = "55555555-5555-4555-8555-555555555555";
    private static final String RECONFIRM_ID = "77777777-7777-4777-8777-777777777777";

    @Mock
    private BookmarkDao bookmarkDao;
    @Mock
    private BookmarkSyncPairDao pairDao;
    @Mock
    private BookmarkSyncItemDao itemDao;
    @Mock
    private PinYinService pinYinService;
    @Mock
    private UserApi userApi;

    private BookmarkSyncServiceImpl service;

    @BeforeEach
    void setUp() {
        service = new BookmarkSyncServiceImpl(bookmarkDao, pairDao, itemDao, pinYinService, userApi);
        lenient().when(pairDao.updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong()))
                .thenReturn(1);
    }

    @Test
    void browserPreviewCountsNestedDeletesAndPairsRepeatedRecordsIndividuallyWithoutWrites() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark duplicateFolder = folder(20, ".10", "重复目录", 1);
        Bookmark duplicateA = bookmark(21, ".10.20", "相同书签", "https://same.example", 1);
        Bookmark duplicateB = bookmark(22, ".10.20", "相同书签", "https://same.example", 2);
        Bookmark oldFolder = folder(30, ".10", "旧目录", 2);
        Bookmark oldChild = bookmark(31, ".10.30", "旧书签", "https://old.example", 1);
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10"))
                .thenReturn(List.of(duplicateFolder, duplicateA, duplicateB, oldFolder, oldChild));

        BookmarkSyncOverwritePreviewVo preview = service.previewOverwrite(7,
                previewBody("KEEP_BROWSER", List.of(chromeFolder("chrome-folder", "重复目录", List.of(
                        chromeBookmark("same-1", "相同书签", "https://same.example"),
                        chromeBookmark("same-2", "相同书签", "https://same.example"))))));

        assertEquals(2, preview.getDeletedCount());
        assertEquals(1, preview.getTree().size());
        assertEquals(20, preview.getTree().get(0).getAppId());
        assertEquals("chrome-folder", preview.getTree().get(0).getChromeId());
        assertEquals(21, preview.getTree().get(0).getChildren().get(0).getAppId());
        assertEquals(22, preview.getTree().get(0).getChildren().get(1).getAppId());
        assertEquals(64, preview.getFingerprint().length());
        assertEquals(0, preview.getAffectedProfiles().size());
        verifyNoInteractions(itemDao, pinYinService, userApi);
        verify(bookmarkDao, never()).insertOne(any());
        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
    }

    @Test
    void appPreviewCountsChromeDeletesAndReportsEveryAffectedProfilePair() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark folder = folder(11, ".10", "要保留", 1);
        Bookmark child = bookmark(12, ".10.11", "书签", "https://keep.example", 1);
        when(pairDao.selectByUser(7)).thenReturn(List.of(otherPair(OTHER_PROFILE_ID, OTHER_PAIR_ID, 10)));
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(folder, child));

        BookmarkSyncOverwritePreviewVo preview = service.previewOverwrite(7,
                previewBody("KEEP_APP", List.of(chromeFolder("chrome-folder", "浏览器旧目录", List.of(
                        chromeBookmark("chrome-old", "旧书签", "https://old.example"))))));

        assertEquals(2, preview.getDeletedCount());
        assertEquals(1, preview.getTree().size());
        assertEquals(11, preview.getTree().get(0).getAppId());
        assertNull(preview.getTree().get(0).getChromeId());
        assertEquals(12, preview.getTree().get(0).getChildren().get(0).getAppId());
        assertEquals(1, preview.getAffectedProfiles().size());
        assertEquals(OTHER_PROFILE_ID, preview.getAffectedProfiles().get(0).getProfileUuid());
        verifyNoInteractions(itemDao, pinYinService, userApi);
    }

    @Test
    void replacementPreviewExcludesOnlyTheChosenOldPairFromOverlapChecks() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        BookmarkSyncPairPo oldPair = otherPair(PROFILE_ID, OTHER_PAIR_ID, 10);
        when(pairDao.selectByUser(7)).thenReturn(List.of(oldPair));
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        BookmarkSyncOverwritePreviewBody body = previewBody("KEEP_BROWSER", List.of());
        body.setReplacementPairId(OTHER_PAIR_ID);

        BookmarkSyncOverwritePreviewVo preview = service.previewOverwrite(7, body);

        assertEquals(0, preview.getAffectedProfiles().size());
        verifyNoInteractions(itemDao, pinYinService, userApi);
    }

    @Test
    void staleReplacementKeepsOldPairUntilFreshConfirmation() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        BookmarkSyncPairPo oldPair = otherPair(PROFILE_ID, OTHER_PAIR_ID, 10);
        oldPair.setId(30L);
        when(pairDao.selectByUser(7)).thenReturn(List.of(oldPair));
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        BookmarkSyncOverwritePreviewBody preview = previewBody("KEEP_APP", List.of());
        preview.setReplacementPairId(OTHER_PAIR_ID);
        String fingerprint = service.previewOverwrite(7, preview).getFingerprint();

        Bookmark after = bookmark(11, ".10", "预览后的书签", "https://new.example", 1);
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(oldPair));
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(after));
        BookmarkSyncOverwriteConfirmBody confirm = confirmBody("KEEP_APP", List.of(), fingerprint);
        confirm.setReplacementPairId(OTHER_PAIR_ID);

        BookmarkSyncOverwriteConfirmVo stale = service.confirmOverwrite(7, confirm);

        assertTrue(stale.isStale());
        verify(pairDao, never()).deleteById(30L);
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));

        confirm.setFingerprint(stale.getPreview().getFingerprint());
        when(pairDao.deleteById(30L)).thenReturn(1);
        assertFalse(service.confirmOverwrite(7, confirm).isStale());
        InOrder writes = inOrder(pairDao);
        writes.verify(pairDao).deleteById(30L);
        writes.verify(pairDao).insert(any(BookmarkSyncPairPo.class));
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verifyNoInteractions(userApi);
    }

    @Test
    void staleApplicationSnapshotReturnsFreshPreviewWithoutWrites() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark before = bookmark(11, ".10", "预览值", "https://before.example", 1);
        Bookmark after = bookmark(11, ".10", "已修改", "https://after.example", 1);
        BookmarkSyncNodeBody chromeTree = chromeBookmark("chrome-1", "浏览器值", "https://browser.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(before));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_BROWSER", List.of(chromeTree)))
                .getFingerprint();

        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(after));
        BookmarkSyncOverwriteConfirmVo result = service.confirmOverwrite(7,
                confirmBody("KEEP_BROWSER", List.of(chromeTree), fingerprint));

        assertTrue(result.isStale());
        assertFalse(result.isReplayed());
        assertEquals("浏览器值", result.getPreview().getTree().get(0).getTitle());
        assertFalse(fingerprint.equals(result.getPreview().getFingerprint()));
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));
        verify(pairDao, never()).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
        verify(bookmarkDao, never()).insertOne(any());
        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verifyNoInteractions(itemDao, pinYinService, userApi);
    }

    @Test
    void browserConfirmReplacesApplicationSubtreeAndCreatesStableMappings() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark same = bookmark(11, ".10", "保留", "https://keep.example", 1);
        Bookmark obsolete = bookmark(12, ".10", "删除", "https://delete.example", 2);
        BookmarkSyncNodeBody chromeTree = chromeBookmark("chrome-keep", "保留", "https://keep.example/");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(same, obsolete));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_BROWSER", List.of(chromeTree)))
                .getFingerprint();

        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(same, obsolete));
        doAnswer(invocation -> {
            BookmarkSyncItemPo item = invocation.getArgument(0);
            item.setId(31L);
            return 1;
        }).when(itemDao).insert(any(BookmarkSyncItemPo.class));
        BookmarkSyncOverwriteConfirmVo result = service.confirmOverwrite(7,
                confirmBody("KEEP_BROWSER", List.of(chromeTree), fingerprint));

        assertFalse(result.isStale());
        assertFalse(result.isReplayed());
        assertEquals(1, result.getTree().size());
        assertEquals(11, result.getTree().get(0).getAppId());
        assertEquals("chrome-keep", result.getTree().get(0).getChromeId());
        verify(bookmarkDao).deleteUserBookmark(7, List.of(12));
        verify(pairDao).insert(any(BookmarkSyncPairPo.class));
        ArgumentCaptor<BookmarkSyncItemPo> itemCaptor = ArgumentCaptor.forClass(BookmarkSyncItemPo.class);
        verify(itemDao).insert(itemCaptor.capture());
        assertEquals(11, itemCaptor.getValue().getAppBookmarkId());
        assertEquals("chrome-keep", itemCaptor.getValue().getChromeId());
        verify(userApi).versionPlus(7);
    }

    @Test
    void appConfirmKeepsApplicationContentAndRegistersOnlyMatchedChromeRecords() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncNodeBody chromeTree = chromeBookmark("chrome-keep", "保留", "https://keep.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_APP", List.of(chromeTree)))
                .getFingerprint();

        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        doAnswer(invocation -> {
            BookmarkSyncItemPo item = invocation.getArgument(0);
            item.setId(41L);
            return 1;
        }).when(itemDao).insert(any(BookmarkSyncItemPo.class));
        BookmarkSyncOverwriteConfirmVo result = service.confirmOverwrite(7,
                confirmBody("KEEP_APP", List.of(chromeTree), fingerprint));

        assertFalse(result.isStale());
        assertEquals("chrome-keep", result.getTree().get(0).getChromeId());
        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).insertOne(any());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(userApi, never()).versionPlus(7);
        verify(itemDao).insert(any(BookmarkSyncItemPo.class));
    }

    @Test
    void confirmReplayReturnsRecordedTreeWithoutSecondWrites() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        BookmarkSyncNodeBody chromeTree = chromeBookmark("chrome-1", "浏览器书签", "https://browser.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_BROWSER", List.of(chromeTree)))
                .getFingerprint();

        BookmarkSyncPairPo[] inserted = new BookmarkSyncPairPo[1];
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of());
        doAnswer(invocation -> {
            inserted[0] = invocation.getArgument(0);
            return 1;
        }).when(pairDao).insert(any(BookmarkSyncPairPo.class));
        doAnswer(invocation -> {
            Bookmark value = invocation.getArgument(0);
            value.setBookmarkId(71);
            return null;
        }).when(bookmarkDao).insertOne(any());
        doAnswer(invocation -> {
            BookmarkSyncItemPo item = invocation.getArgument(0);
            item.setId(51L);
            return 1;
        }).when(itemDao).insert(any(BookmarkSyncItemPo.class));
        service.confirmOverwrite(7, confirmBody("KEEP_BROWSER", List.of(chromeTree), fingerprint));

        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(inserted[0]));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(inserted[0]);
        BookmarkSyncOverwriteConfirmBody lookup = confirmBody("KEEP_BROWSER", List.of(chromeTree), fingerprint);
        lookup.setReceiptOnly(true);
        BookmarkSyncOverwriteConfirmVo replay = service.confirmOverwrite(7, lookup);

        assertTrue(replay.isReplayed());
        assertEquals(1, replay.getTree().size());
        verify(pairDao, times(1)).insert(any(BookmarkSyncPairPo.class));
        verify(itemDao, times(1)).insert(any(BookmarkSyncItemPo.class));
        verify(pairDao, times(1)).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
    }

    @Test
    void receiptLookupBeforeAcceptanceDoesNotOverwriteApplication() {
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        BookmarkSyncOverwriteConfirmBody lookup = confirmBody("KEEP_BROWSER", List.of(), "a".repeat(64));
        lookup.setReceiptOnly(true);

        BookmarkSyncOverwriteConfirmVo result = service.confirmOverwrite(7, lookup);

        assertTrue(result.isStale());
        assertNull(result.getPreview());
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));
        verifyNoInteractions(bookmarkDao, itemDao, userApi);
    }

    @Test
    void pendingApplicationOverwriteCanRefreshAfterChromeDrift() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncNodeBody chromeBefore = chromeBookmark("chrome-old", "旧书签", "https://old.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        String firstFingerprint = service.previewOverwrite(7, previewBody("KEEP_APP", List.of(chromeBefore)))
                .getFingerprint();

        BookmarkSyncPairPo[] inserted = new BookmarkSyncPairPo[1];
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        doAnswer(invocation -> {
            inserted[0] = invocation.getArgument(0);
            return 1;
        }).when(pairDao).insert(any(BookmarkSyncPairPo.class));
        service.confirmOverwrite(7, confirmBody("KEEP_APP", List.of(chromeBefore), firstFingerprint));

        BookmarkSyncNodeBody chromeAfter = chromeFolder("chrome-new-root", "容器", List.of(
                chromeBefore, chromeBookmark("chrome-new", "确认后新增", "https://new.example")));
        when(pairDao.selectByUser(7)).thenReturn(List.of(inserted[0]));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(inserted[0]);
        BookmarkSyncOverwritePreviewVo fresh = service.previewOverwrite(7,
                previewBody("KEEP_APP", List.of(chromeAfter)));
        assertTrue(fresh.getAffectedProfiles().isEmpty());

        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(inserted[0]));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID)).thenReturn(List.of());
        BookmarkSyncOverwriteConfirmBody reconfirm = confirmBody("KEEP_APP", List.of(chromeAfter),
                fresh.getFingerprint());
        reconfirm.setOperationId(RECONFIRM_ID);
        BookmarkSyncOverwriteConfirmVo result = service.confirmOverwrite(7, reconfirm);

        assertFalse(result.isReplayed());
        assertEquals(RECONFIRM_ID, result.getOperationId());
        verify(pairDao, times(1)).insert(any(BookmarkSyncPairPo.class));
        verify(pairDao, times(2)).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void replayWithChromeInsertedAfterAcceptanceReturnsFreshPreviewWithoutDeletion() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncNodeBody approved = chromeBookmark("chrome-old", "旧书签", "https://old.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_APP", List.of(approved)))
                .getFingerprint();

        BookmarkSyncPairPo[] inserted = new BookmarkSyncPairPo[1];
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        doAnswer(invocation -> {
            inserted[0] = invocation.getArgument(0);
            return 1;
        }).when(pairDao).insert(any(BookmarkSyncPairPo.class));
        service.confirmOverwrite(7, confirmBody("KEEP_APP", List.of(approved), fingerprint));

        BookmarkSyncNodeBody changed = chromeFolder("chrome-root-input", "确认后新增", List.of(approved,
                chromeBookmark("chrome-new", "新增", "https://new.example")));
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(inserted[0]));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(inserted[0]);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        BookmarkSyncOverwriteConfirmVo replay = service.confirmOverwrite(7,
                confirmBody("KEEP_APP", List.of(changed), fingerprint));

        assertTrue(replay.isStale());
        assertEquals(3, replay.getPreview().getDeletedCount());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(pairDao, times(1)).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
    }

    @Test
    void confirmLocksAllRegisteredApplicationRootsBeforeCalculatingImpact() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark otherRoot = folder(20, ".10", "其他配置子目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncNodeBody chromeTree = chromeBookmark("chrome-1", "保留", "https://keep.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_APP", List.of(chromeTree)))
                .getFingerprint();

        BookmarkSyncPairPo other = otherPair(OTHER_PROFILE_ID, OTHER_PAIR_ID, 20);
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(other));
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.selectForUpdate(7, 20)).thenReturn(otherRoot);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        BookmarkSyncOverwriteConfirmVo result = service.confirmOverwrite(7,
                confirmBody("KEEP_APP", List.of(chromeTree), fingerprint));

        assertTrue(result.isStale());
        assertEquals(1, result.getPreview().getAffectedProfiles().size());
        assertEquals(OTHER_PROFILE_ID, result.getPreview().getAffectedProfiles().get(0).getProfileUuid());
        InOrder order = inOrder(bookmarkDao);
        order.verify(bookmarkDao).selectForUpdate(7, 10);
        order.verify(bookmarkDao).selectForUpdate(7, 20);
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));
    }

    @Test
    void finalizeRejectsApplicationChangedAfterKeepAppConfirmation() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncNodeBody chromeOld = chromeBookmark("chrome-old", "旧书签", "https://old.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_APP", List.of(chromeOld)))
                .getFingerprint();

        BookmarkSyncPairPo[] inserted = new BookmarkSyncPairPo[1];
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        doAnswer(invocation -> {
            inserted[0] = invocation.getArgument(0);
            return 1;
        }).when(pairDao).insert(any(BookmarkSyncPairPo.class));
        service.confirmOverwrite(7, confirmBody("KEEP_APP", List.of(chromeOld), fingerprint));

        Bookmark changed = bookmark(11, ".10", "确认后修改", "https://changed.example", 1);
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(inserted[0]));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(inserted[0]);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(changed));
        CustomException error = assertThrows(CustomException.class,
                () -> service.finalizeOverwrite(7,
                        finalizeBody(List.of(applyBookmark(11, "chrome-created", "保留", "https://keep.example")))));

        assertEquals("应用书签在首次同步确认后发生变化，请重新预览并确认", error.getMessage());
        verify(itemDao, never()).insert(any(BookmarkSyncItemPo.class));
        verify(pairDao, times(1)).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
    }

    @Test
    void stateApplicationRevisionIgnoresChromeMappingMetadata() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncPairPo pair = otherPair(PROFILE_ID, PAIR_ID, 10);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(11, "chrome-a")));

        BookmarkSyncStateVo first = service.getState(7, PAIR_ID, PROFILE_ID);
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(11, "chrome-b")));
        BookmarkSyncStateVo second = service.getState(7, PAIR_ID, PROFILE_ID);

        assertEquals(first.getAppRevision(), second.getAppRevision());
        assertFalse(first.getRevision().equals(second.getRevision()));
    }

    @Test
    void finalizeRegistersCreatedChromeIdsWithoutChangingApplicationContent() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark keep = bookmark(11, ".10", "保留", "https://keep.example", 1);
        BookmarkSyncNodeBody chromeOld = chromeBookmark("chrome-old", "旧书签", "https://old.example");
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(keep));
        String fingerprint = service.previewOverwrite(7, previewBody("KEEP_APP", List.of(chromeOld)))
                .getFingerprint();

        BookmarkSyncPairPo[] inserted = new BookmarkSyncPairPo[1];
        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        doAnswer(invocation -> {
            inserted[0] = invocation.getArgument(0);
            return 1;
        }).when(pairDao).insert(any(BookmarkSyncPairPo.class));
        service.confirmOverwrite(7, confirmBody("KEEP_APP", List.of(chromeOld), fingerprint));

        when(pairDao.selectByUserForUpdate(7)).thenReturn(List.of(inserted[0]));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(inserted[0]);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(keep));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID)).thenReturn(List.of());
        BookmarkSyncItemPo[] createdMapping = new BookmarkSyncItemPo[1];
        doAnswer(invocation -> {
            BookmarkSyncItemPo item = invocation.getArgument(0);
            item.setId(61L);
            createdMapping[0] = item;
            return 1;
        }).when(itemDao).insert(any(BookmarkSyncItemPo.class));
        BookmarkSyncOverwriteFinalizeVo result = service.finalizeOverwrite(7,
                finalizeBody(List.of(applyBookmark(11, "chrome-created", "保留", "https://keep.example"))));

        assertFalse(result.isReplayed());
        assertEquals("chrome-created", result.getTree().get(0).getChromeId());
        ArgumentCaptor<BookmarkSyncItemPo> itemCaptor = ArgumentCaptor.forClass(BookmarkSyncItemPo.class);
        verify(itemDao).insert(itemCaptor.capture());
        assertEquals(11, itemCaptor.getValue().getAppBookmarkId());
        assertEquals("chrome-created", itemCaptor.getValue().getChromeId());
        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).insertOne(any());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(userApi, never()).versionPlus(7);

        BookmarkSyncOverwriteFinalizeVo replay = service.finalizeOverwrite(7,
                finalizeBody(List.of(applyBookmark(11, "chrome-created", "保留", "https://keep.example"))));
        assertTrue(replay.isReplayed());
        verify(itemDao, times(1)).insert(any(BookmarkSyncItemPo.class));
    }

    @Test
    void rejectsOverwritePreviewForForeignRootBeforeWrites() {
        when(pairDao.selectByUser(7)).thenReturn(List.of());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(null);

        CustomException error = assertThrows(CustomException.class,
                () -> service.previewOverwrite(7, previewBody("KEEP_APP", List.of())));

        assertEquals("应用同步目录不存在或无权访问", error.getMessage());
        verifyNoInteractions(itemDao, pinYinService, userApi);
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));
    }

    private static BookmarkSyncOverwritePreviewBody previewBody(String direction, List<BookmarkSyncNodeBody> tree) {
        BookmarkSyncOverwritePreviewBody body = new BookmarkSyncOverwritePreviewBody();
        body.setPairId(PAIR_ID);
        body.setProfileUuid(PROFILE_ID);
        body.setChromeRootId("chrome-root");
        body.setChromeRootTitle("Chrome 根目录");
        body.setChromeRootParentId("1");
        body.setAppRootBookmarkId(10);
        body.setDirection(direction);
        body.setChromeTree(tree);
        return body;
    }

    private static BookmarkSyncOverwriteConfirmBody confirmBody(String direction, List<BookmarkSyncNodeBody> tree,
            String fingerprint) {
        BookmarkSyncOverwriteConfirmBody body = new BookmarkSyncOverwriteConfirmBody();
        body.setPairId(PAIR_ID);
        body.setProfileUuid(PROFILE_ID);
        body.setChromeRootId("chrome-root");
        body.setChromeRootTitle("Chrome 根目录");
        body.setChromeRootParentId("1");
        body.setAppRootBookmarkId(10);
        body.setDirection(direction);
        body.setChromeTree(tree);
        body.setFingerprint(fingerprint);
        body.setOperationId(OPERATION_ID);
        return body;
    }

    private static BookmarkSyncOverwriteFinalizeBody finalizeBody(List<BookmarkSyncApplyNodeBody> tree) {
        BookmarkSyncOverwriteFinalizeBody body = new BookmarkSyncOverwriteFinalizeBody();
        body.setPairId(PAIR_ID);
        body.setProfileUuid(PROFILE_ID);
        body.setConfirmationId(OPERATION_ID);
        body.setFinalizeOperationId("66666666-6666-4666-8666-666666666666");
        body.setTree(tree);
        return body;
    }

    private static BookmarkSyncApplyNodeBody applyBookmark(int appId, String chromeId, String title, String url) {
        BookmarkSyncApplyNodeBody body = new BookmarkSyncApplyNodeBody();
        body.setAppId(appId);
        body.setChromeId(chromeId);
        body.setTitle(title);
        body.setUrl(url);
        return body;
    }

    private static BookmarkSyncPairPo otherPair(String profileUuid, String pairId, int appRootId) {
        BookmarkSyncPairPo pair = new BookmarkSyncPairPo();
        pair.setPairId(pairId);
        pair.setUserId(7);
        pair.setProfileUuid(profileUuid);
        pair.setChromeRootId("other-chrome-root");
        pair.setAppRootBookmarkId(appRootId);
        return pair;
    }

    private static Bookmark folder(int id, String path, String name, int sort) {
        Bookmark bookmark = new Bookmark(7, path, name, 1L, sort);
        bookmark.setBookmarkId(id);
        return bookmark;
    }

    private static Bookmark bookmark(int id, String path, String name, String url, int sort) {
        Bookmark bookmark = new Bookmark(7, path, name, url, "", 1L, sort);
        bookmark.setBookmarkId(id);
        return bookmark;
    }

    private static BookmarkSyncItemPo mapping(int appId, String chromeId) {
        BookmarkSyncItemPo item = new BookmarkSyncItemPo();
        item.setAppBookmarkId(appId);
        item.setChromeId(chromeId);
        return item;
    }

    private static BookmarkSyncNodeBody chromeBookmark(String id, String title, String url) {
        BookmarkSyncNodeBody body = new BookmarkSyncNodeBody();
        body.setId(id);
        body.setTitle(title);
        body.setUrl(url);
        body.setChildren(new ArrayList<>());
        return body;
    }

    private static BookmarkSyncNodeBody chromeFolder(String id, String title, List<BookmarkSyncNodeBody> children) {
        BookmarkSyncNodeBody body = new BookmarkSyncNodeBody();
        body.setId(id);
        body.setTitle(title);
        body.setChildren(children);
        return body;
    }
}
