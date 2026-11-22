package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncItemDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncPairDao;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncCopyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncMergeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncUnpairBody;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncItemPo;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncMergeVo;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.ArrayList;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

/**
 * Chrome 首次同步合并服务单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class BookmarkSyncServiceImplTest {
    private static final String PAIR_ID = "11111111-1111-4111-8111-111111111111";
    private static final String PROFILE_ID = "22222222-2222-4222-8222-222222222222";
    private static final String PAIR_B_ID = "33333333-3333-4333-8333-333333333333";
    private static final String PROFILE_B_ID = "44444444-4444-4444-8444-444444444444";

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
    }

    @Test
    void rejectsMissingOrForeignApplicationRoot() {
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(null);

        CustomException error = assertThrows(CustomException.class, () -> service.merge(7, mergeBody(List.of())));

        assertEquals("应用同步目录不存在或无权访问", error.getMessage());
        verifyNoInteractions(itemDao, pinYinService, userApi);
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));
    }

    @Test
    void duplicateApplicationBookmarksArePairedOneByOneAndRemainOnBothSides() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark first = bookmark(11, ".10", "相同书签", "https://example.com", 1);
        Bookmark second = bookmark(12, ".10", "相同书签", "https://example.com", 2);
        BookmarkSyncPairPo pair = pair();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(first, second));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());

        BookmarkSyncMergeVo result = service.merge(7, mergeBody(List.of(chromeBookmark("chrome-1", "相同书签", "https://example.com"))));

        assertEquals(2, result.getTree().size());
        assertEquals(11, result.getTree().get(0).getAppId());
        assertEquals("chrome-1", result.getTree().get(0).getChromeId());
        assertEquals(12, result.getTree().get(1).getAppId());
        assertNull(result.getTree().get(1).getChromeId());
        verify(itemDao).insert(any(BookmarkSyncItemPo.class));
        verify(bookmarkDao, never()).insertOne(any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void insertsChromeOnlyTreeWithParentPathAndInvalidatesVersionOnce() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        BookmarkSyncPairPo pair = pair();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        doAnswer(invocation -> {
            Bookmark inserted = invocation.getArgument(0);
            inserted.setBookmarkId(inserted.getType() == Bookmark.FOLDER_TYPE ? 21 : 22);
            return null;
        }).when(bookmarkDao).insertOne(any());

        BookmarkSyncNodeBody folder = chromeFolder("chrome-folder", "Chrome目录",
                List.of(chromeBookmark("chrome-bookmark", "Chrome书签", "https://chrome.example")));
        BookmarkSyncMergeVo result = service.merge(7, mergeBody(List.of(folder)));

        assertEquals(1, result.getTree().size());
        assertEquals(21, result.getTree().get(0).getAppId());
        assertEquals("chrome-folder", result.getTree().get(0).getChromeId());
        assertEquals(1, result.getTree().get(0).getChildren().size());
        assertEquals(22, result.getTree().get(0).getChildren().get(0).getAppId());
        verify(bookmarkDao, org.mockito.Mockito.times(2)).insertOne(any());
        verify(pinYinService, org.mockito.Mockito.times(2)).changeBookmark(any());
        verify(userApi).versionPlus(7);
    }

    @Test
    void usesStoredIdentityOnRetryWithoutDuplicatingOrChangingVersion() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark appBookmark = bookmark(11, ".10", "原应用书签", "https://example.com", 1);
        BookmarkSyncPairPo pair = pair();
        BookmarkSyncItemPo item = new BookmarkSyncItemPo();
        item.setPairId(PAIR_ID);
        item.setAppBookmarkId(11);
        item.setChromeId("chrome-copied");
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appBookmark));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(item));

        BookmarkSyncMergeVo result = service.merge(7,
                mergeBody(List.of(chromeBookmark("chrome-copied", "原应用书签", "https://example.com"))));

        assertEquals("chrome-copied", result.getTree().get(0).getChromeId());
        verify(bookmarkDao, never()).insertOne(any());
        verify(itemDao, never()).insert(any(BookmarkSyncItemPo.class));
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void retryRematchesCopiedDuplicateWithoutInsertingAgain() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark first = bookmark(11, ".10", "共同书签", "https://example.com", 1);
        Bookmark second = bookmark(12, ".10", "共同书签", "https://example.com", 2);
        BookmarkSyncPairPo pair = pair();
        BookmarkSyncItemPo firstMapping = new BookmarkSyncItemPo();
        firstMapping.setPairId(PAIR_ID);
        firstMapping.setAppBookmarkId(11);
        firstMapping.setChromeId("chrome-1");
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(first, second));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(firstMapping));

        BookmarkSyncMergeVo result = service.merge(7, mergeBody(List.of(
                chromeBookmark("chrome-1", "共同书签", "https://example.com"),
                chromeBookmark("chrome-copy", "共同书签", "https://example.com"))));

        assertEquals("chrome-1", result.getTree().get(0).getChromeId());
        assertEquals("chrome-copy", result.getTree().get(1).getChromeId());
        verify(bookmarkDao, never()).insertOne(any());
        verify(itemDao).insert(any(BookmarkSyncItemPo.class));
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void discardsMappedFolderAndDescendantsAfterFolderLeavesSelectedSubtree() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark appFolder = folder(20, ".10", "离开范围的目录", 1);
        Bookmark child = bookmark(21, ".10.20", "目录内书签", "https://example.com", 1);
        BookmarkSyncPairPo pair = pair();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appFolder, child));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(
                mapping(101, 20, "chrome-folder-outside"),
                mapping(102, 21, "chrome-child-outside")));

        BookmarkSyncMergeVo result = service.merge(7, mergeBody(List.of()));

        assertEquals(1, result.getTree().size());
        assertNull(result.getTree().get(0).getChromeId());
        assertNull(result.getTree().get(0).getChildren().get(0).getChromeId());
        verify(itemDao).deleteById(101L);
        verify(itemDao).deleteById(102L);
        verify(bookmarkDao, never()).insertOne(any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void discardsStaleMappingWhenMappedChromeNodeNowLivesInAnotherFolder() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark appFolder = folder(20, ".10", "应用目录", 1);
        Bookmark appBookmark = bookmark(21, ".10.20", "移动书签", "https://example.com", 1);
        BookmarkSyncPairPo pair = pair();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appFolder, appBookmark));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(101, 21, "chrome-moved")));
        doAnswer(invocation -> {
            Bookmark inserted = invocation.getArgument(0);
            inserted.setBookmarkId(inserted.getType() == Bookmark.FOLDER_TYPE ? 22 : 23);
            return null;
        }).when(bookmarkDao).insertOne(any());

        BookmarkSyncMergeVo result = service.merge(7, mergeBody(List.of(
                chromeFolder("chrome-other", "Chrome 其他目录",
                        List.of(chromeBookmark("chrome-moved", "移动书签", "https://example.com"))))));

        assertEquals(2, result.getTree().size());
        assertEquals("应用目录", result.getTree().get(0).getTitle());
        assertNull(result.getTree().get(0).getChildren().get(0).getChromeId());
        assertEquals("Chrome 其他目录", result.getTree().get(1).getTitle());
        assertEquals("chrome-moved", result.getTree().get(1).getChildren().get(0).getChromeId());
        verify(itemDao).deleteById(101L);
        verify(userApi).versionPlus(7);
    }

    @Test
    void acceptsVerifiedCopyAssociationBeforeContentComparison() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark appBookmark = bookmark(11, ".10", "示例", "https://example.com", 1);
        BookmarkSyncPairPo pair = pair();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appBookmark));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        BookmarkSyncMergeBody body = mergeBody(List.of(
                chromeBookmark("chrome-copy", "示例", "https://example.com/")));
        body.setCopyAssociations(List.of(copyAssociation(11, "chrome-copy", "chrome-root")));

        BookmarkSyncMergeVo result = service.merge(7, body);

        assertEquals("chrome-copy", result.getTree().get(0).getChromeId());
        verify(bookmarkDao, never()).insertOne(any());
        verify(itemDao).insert(any(BookmarkSyncItemPo.class));
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void doesNotNormalizeUnrelatedBrowserUrlToMergeExistingRecords() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        Bookmark appBookmark = bookmark(11, ".10", "示例", "https://example.com", 1);
        BookmarkSyncPairPo pair = pair();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appBookmark));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        doAnswer(invocation -> {
            Bookmark inserted = invocation.getArgument(0);
            inserted.setBookmarkId(12);
            return null;
        }).when(bookmarkDao).insertOne(any());

        BookmarkSyncMergeVo result = service.merge(7, mergeBody(List.of(
                chromeBookmark("chrome-independent", "示例", "https://example.com/"))));

        assertEquals(2, result.getTree().size());
        assertNull(result.getTree().get(0).getChromeId());
        assertEquals("chrome-independent", result.getTree().get(1).getChromeId());
        verify(userApi).versionPlus(7);
    }

    @Test
    void rejectsPairIdReusedForDifferentBinding() {
        BookmarkSyncPairPo pair = pair();
        pair.setChromeRootId("another-root");
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);

        CustomException error = assertThrows(CustomException.class, () -> service.merge(7, mergeBody(List.of())));

        assertEquals("配对标识已绑定到其他目录或账号", error.getMessage());
        verifyNoInteractions(bookmarkDao);
    }

    @Test
    void rejectsNestedApplicationRootsBeforeWrites() {
        Bookmark ancestor = folder(5, "", "已配对目录", 1);
        Bookmark nestedCandidate = folder(10, ".5", "子目录", 1);
        BookmarkSyncPairPo existing = pair();
        existing.setPairId("33333333-3333-4333-8333-333333333333");
        existing.setChromeRootId("chrome-other-root");
        existing.setAppRootBookmarkId(5);
        when(pairDao.selectByProfileForUpdate(7, PROFILE_ID)).thenReturn(List.of(existing));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(null);
        when(bookmarkDao.selectForUpdate(7, 5)).thenReturn(ancestor);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(nestedCandidate);

        CustomException error = assertThrows(CustomException.class, () -> service.merge(7, mergeBody(List.of())));

        assertEquals("同步目录范围重叠，请先移开重叠目录", error.getMessage());
        verify(bookmarkDao, never()).getSubtreeByPath(7, ".10");
        verify(bookmarkDao, never()).insertOne(any());
        verify(pairDao, never()).insert(any(BookmarkSyncPairPo.class));
    }

    @Test
    void registrationScopeLookupIsBoundToUserAndProfile() {
        Bookmark root = folder(10, "", "应用根目录", 1);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(null);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());

        service.merge(7, mergeBody(List.of()));

        verify(pairDao).selectByProfileForUpdate(7, PROFILE_ID);
        verify(pairDao).insert(any(BookmarkSyncPairPo.class));
    }

    @Test
    void profilesCanShareApplicationRootWithIndependentMappingsAndIdenticalChromeIds() {
        Bookmark root = folder(10, "", "共享应用根目录", 1);
        Bookmark appBookmark = bookmark(11, ".10", "共享书签", "https://shared.example", 1);
        BookmarkSyncPairPo pairA = pair();
        BookmarkSyncPairPo pairB = pairB();
        when(pairDao.selectByProfileForUpdate(7, PROFILE_ID)).thenReturn(List.of());
        when(pairDao.selectByProfileForUpdate(7, PROFILE_B_ID)).thenReturn(List.of());
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(null);
        when(pairDao.selectByPairId(PAIR_B_ID)).thenReturn(null);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appBookmark));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        when(itemDao.selectByPairId(PAIR_B_ID)).thenReturn(List.of());

        BookmarkSyncNodeBody chromeBookmark = chromeBookmark("same-chrome-node", "共享书签",
                "https://shared.example");
        BookmarkSyncMergeVo resultA = service.merge(7,
                mergeBody(pairA.getPairId(), pairA.getProfileUuid(), pairA.getChromeRootId(), List.of(chromeBookmark)));
        BookmarkSyncMergeVo resultB = service.merge(7,
                mergeBody(pairB.getPairId(), pairB.getProfileUuid(), pairB.getChromeRootId(), List.of(chromeBookmark)));

        assertEquals("same-chrome-node", resultA.getTree().get(0).getChromeId());
        assertEquals("same-chrome-node", resultB.getTree().get(0).getChromeId());
        ArgumentCaptor<BookmarkSyncItemPo> itemCaptor = ArgumentCaptor.forClass(BookmarkSyncItemPo.class);
        verify(itemDao, times(2)).insert(itemCaptor.capture());
        assertEquals(2, itemCaptor.getAllValues().size());
        assertEquals(PAIR_ID, itemCaptor.getAllValues().get(0).getPairId());
        assertEquals(PAIR_B_ID, itemCaptor.getAllValues().get(1).getPairId());
        assertEquals(11, itemCaptor.getAllValues().get(0).getAppBookmarkId());
        assertEquals(11, itemCaptor.getAllValues().get(1).getAppBookmarkId());
        assertEquals("same-chrome-node", itemCaptor.getAllValues().get(0).getChromeId());
        assertEquals("same-chrome-node", itemCaptor.getAllValues().get(1).getChromeId());

        ArgumentCaptor<BookmarkSyncPairPo> pairCaptor = ArgumentCaptor.forClass(BookmarkSyncPairPo.class);
        verify(pairDao, times(2)).insert(pairCaptor.capture());
        assertEquals(PAIR_ID, pairCaptor.getAllValues().get(0).getPairId());
        assertEquals(PROFILE_ID, pairCaptor.getAllValues().get(0).getProfileUuid());
        assertEquals(PAIR_B_ID, pairCaptor.getAllValues().get(1).getPairId());
        assertEquals(PROFILE_B_ID, pairCaptor.getAllValues().get(1).getProfileUuid());
        assertEquals(10, pairCaptor.getAllValues().get(0).getAppRootBookmarkId());
        assertEquals(10, pairCaptor.getAllValues().get(1).getAppRootBookmarkId());
    }

    @Test
    void unpairRejectsForeignProfileAndPreservesBookmarks() {
        BookmarkSyncPairPo pair = pair();
        pair.setId(100L);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);

        CustomException error = assertThrows(CustomException.class,
                () -> service.unpair(7, unpairBody(PROFILE_B_ID, "chrome-root", 10)));

        assertEquals("配对标识已绑定到其他目录或账号", error.getMessage());
        verify(pairDao, never()).deleteById(any(java.io.Serializable.class));
        verifyNoInteractions(bookmarkDao, userApi);
    }

    @Test
    void unpairMissingPairIsIdempotent() {
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(null);

        service.unpair(7, unpairBody(PROFILE_ID, "chrome-root", 10));

        verify(pairDao, never()).deleteById(any(java.io.Serializable.class));
        verifyNoInteractions(bookmarkDao, itemDao, userApi);
    }

    @Test
    void unpairDeletesOnlyPairRecordAndLeavesBookmarksUntouched() {
        BookmarkSyncPairPo pair = pair();
        pair.setId(100L);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(pairDao.deleteById(100L)).thenReturn(1);

        service.unpair(7, unpairBody(PROFILE_ID, "chrome-root", 10));

        verify(pairDao).selectByProfileForUpdate(7, PROFILE_ID);
        verify(pairDao).deleteById(100L);
        verifyNoInteractions(bookmarkDao, itemDao, pinYinService, userApi);
    }

    @Test
    void rejectsDuplicateChromeIdsBeforeReads() {
        BookmarkSyncNodeBody first = chromeBookmark("duplicate", "一", "https://one.example");
        BookmarkSyncNodeBody second = chromeBookmark("duplicate", "二", "https://two.example");

        CustomException error = assertThrows(CustomException.class,
                () -> service.merge(7, mergeBody(List.of(first, second))));

        assertTrue(error.getMessage().contains("重复节点 id"));
        verifyNoInteractions(bookmarkDao, pairDao, itemDao, pinYinService, userApi);
    }

    @Test
    void rejectsOverlongTitleWithChineseMessage() {
        BookmarkSyncNodeBody node = chromeBookmark("chrome-1", "书".repeat(2001), "https://example.com");

        CustomException error = assertThrows(CustomException.class,
                () -> service.merge(7, mergeBody(List.of(node))));

        assertTrue(error.getMessage().contains("数据库长度限制"));
        verifyNoInteractions(bookmarkDao, pairDao, itemDao, pinYinService, userApi);
    }

    private static BookmarkSyncMergeBody mergeBody(List<BookmarkSyncNodeBody> tree) {
        return mergeBody(PAIR_ID, PROFILE_ID, "chrome-root", tree);
    }

    private static BookmarkSyncMergeBody mergeBody(String pairId, String profileUuid, String chromeRootId,
            List<BookmarkSyncNodeBody> tree) {
        BookmarkSyncMergeBody body = new BookmarkSyncMergeBody();
        body.setPairId(pairId);
        body.setProfileUuid(profileUuid);
        body.setChromeRootId(chromeRootId);
        body.setAppRootBookmarkId(10);
        body.setChromeTree(tree);
        return body;
    }

    private static BookmarkSyncUnpairBody unpairBody(String profileUuid, String chromeRootId, int appRootBookmarkId) {
        BookmarkSyncUnpairBody body = new BookmarkSyncUnpairBody();
        body.setPairId(PAIR_ID);
        body.setProfileUuid(profileUuid);
        body.setChromeRootId(chromeRootId);
        body.setAppRootBookmarkId(appRootBookmarkId);
        return body;
    }

    private static BookmarkSyncPairPo pair() {
        BookmarkSyncPairPo pair = new BookmarkSyncPairPo();
        pair.setPairId(PAIR_ID);
        pair.setUserId(7);
        pair.setProfileUuid(PROFILE_ID);
        pair.setChromeRootId("chrome-root");
        pair.setAppRootBookmarkId(10);
        return pair;
    }

    private static BookmarkSyncPairPo pairB() {
        BookmarkSyncPairPo pair = new BookmarkSyncPairPo();
        pair.setPairId(PAIR_B_ID);
        pair.setUserId(7);
        pair.setProfileUuid(PROFILE_B_ID);
        pair.setChromeRootId("chrome-root-b");
        pair.setAppRootBookmarkId(10);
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

    private static BookmarkSyncItemPo mapping(long id, int appBookmarkId, String chromeId) {
        BookmarkSyncItemPo item = new BookmarkSyncItemPo();
        item.setId(id);
        item.setPairId(PAIR_ID);
        item.setAppBookmarkId(appBookmarkId);
        item.setChromeId(chromeId);
        return item;
    }

    private static BookmarkSyncCopyBody copyAssociation(int appBookmarkId, String chromeId, String chromeParentId) {
        BookmarkSyncCopyBody body = new BookmarkSyncCopyBody();
        body.setAppBookmarkId(appBookmarkId);
        body.setChromeId(chromeId);
        body.setChromeParentId(chromeParentId);
        return body;
    }
}
