package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncItemDao;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkSyncPairDao;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncApplyNodeBody;
import com.fanxb.bookmark.business.bookmark.entity.BookmarkSyncCopyBody;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncItemPo;
import com.fanxb.bookmark.business.bookmark.entity.po.BookmarkSyncPairPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncAcceptedOperationVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncNodeVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncApplyVo;
import com.fanxb.bookmark.business.bookmark.entity.vo.BookmarkSyncStateVo;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.JsonUtil;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.ArrayList;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.lenient;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

/**
 * Chrome 日常同步应用服务单测
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class BookmarkSyncApplyServiceImplTest {
    private static final String PAIR_ID = "11111111-1111-4111-8111-111111111111";
    private static final String PROFILE_ID = "22222222-2222-4222-8222-222222222222";
    private static final String OPERATION_ID = "55555555-5555-4555-8555-555555555555";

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
    void readsOrderedTreeWithAssociationsAndRevision() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark second = bookmark(12, ".10", "B", "https://b.example", 2);
        Bookmark first = bookmark(11, ".10", "A", "https://a.example", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(second, first));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 11, "chrome-11")));

        BookmarkSyncStateVo state = service.getState(7, PAIR_ID, PROFILE_ID);

        assertEquals(2, state.getTree().size());
        assertEquals(11, state.getTree().get(0).getAppId());
        assertEquals("chrome-11", state.getTree().get(0).getChromeId());
        assertEquals(12, state.getTree().get(1).getAppId());
        assertEquals(64, state.getRevision().length());
        assertTrue(state.getRevision().matches("[0-9a-f]{64}"));
    }

    @Test
    void returnsAcceptedSnapshotSeparatelyFromCurrentState() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark current = bookmark(11, ".10", "当前应用值", "https://current.example", 1);
        BookmarkSyncPairPo pair = pair();
        BookmarkSyncNodeVo acceptedNode = new BookmarkSyncNodeVo();
        acceptedNode.setAppId(11);
        acceptedNode.setChromeId("chrome-11");
        acceptedNode.setTitle("已接受浏览器值");
        acceptedNode.setUrl("https://accepted.example");
        BookmarkSyncAcceptedOperationVo accepted = new BookmarkSyncAcceptedOperationVo(OPERATION_ID,
                "accepted-revision", List.of(acceptedNode), 123L);
        pair.setLastOperationId(OPERATION_ID);
        pair.setLastOperationResult(JsonUtil.obj2String(accepted));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(current));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 11, "chrome-11")));

        BookmarkSyncStateVo state = service.getState(7, PAIR_ID, PROFILE_ID, OPERATION_ID);

        assertEquals("当前应用值", state.getTree().get(0).getTitle());
        assertNotNull(state.getAcceptedOperation());
        assertEquals("accepted-revision", state.getAcceptedOperation().getRevision());
        assertEquals("已接受浏览器值", state.getAcceptedOperation().getTree().get(0).getTitle());
    }

    @Test
    void replaysCommittedOperationWithoutReadingOrMutatingTree() {
        BookmarkSyncPairPo pair = pair();
        BookmarkSyncNodeVo acceptedNode = new BookmarkSyncNodeVo();
        acceptedNode.setAppId(12);
        acceptedNode.setTitle("已接受");
        acceptedNode.setUrl("https://accepted.example");
        BookmarkSyncAcceptedOperationVo accepted = new BookmarkSyncAcceptedOperationVo(OPERATION_ID,
                "accepted-revision", List.of(acceptedNode), 123L);
        pair.setLastOperationId(OPERATION_ID);
        pair.setLastOperationResult(JsonUtil.obj2String(accepted));
        when(pairDao.selectByProfileForUpdate(7, PROFILE_ID)).thenReturn(List.of(pair));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair);

        BookmarkSyncApplyVo result = service.apply(7,
                applyBody("stale-revision", List.of(appBookmark(12, null, "不同输入", "https://different.example"))));

        assertTrue(result.isReplayed());
        assertEquals("accepted-revision", result.getRevision());
        assertEquals("已接受", result.getTree().get(0).getTitle());
        verifyNoInteractions(bookmarkDao);
        verify(pairDao, never()).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
    }

    @Test
    void doesNotRecordAcceptanceWhenTreeMutationFails() {
        Bookmark root = folder(10, "", "根目录", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of());
        when(itemDao.selectByPairIdForUpdate(PAIR_ID)).thenReturn(List.of());
        doAnswer(invocation -> {
            throw new IllegalStateException("tree write failed");
        }).when(bookmarkDao).insertOne(any());

        assertThrows(IllegalStateException.class, () -> service.apply(7, applyBody(revision,
                List.of(applyBookmark(null, "chrome-new", "新增", "https://new.example")))));

        verify(pairDao, never()).updateAcceptedOperation(anyString(), anyString(), anyLong(), anyString(), anyLong());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void appliesFieldMovesInsertionsAndFolderSubtreeDeletionOncePerWrite() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark appFolder = folder(11, ".10", "旧目录", 1);
        Bookmark child = bookmark(12, ".10.11", "旧书签", "https://old.example", 1);
        Bookmark deleted = bookmark(13, ".10", "待删除", "https://delete.example", 2);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(appFolder, child, deleted));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(
                mapping(1, 11, "chrome-11"), mapping(2, 12, "chrome-12"), mapping(3, 13, "chrome-13")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();

        BookmarkSyncApplyNodeBody inserted = applyBookmark(null, "chrome-14", "新增", "https://new.example");
        BookmarkSyncApplyNodeBody movedChild = applyBookmark(12, "chrome-12", "新书签", "https://new.example/child");
        BookmarkSyncApplyNodeBody folder = applyFolder(11, "chrome-11", "新目录", List.of(movedChild, inserted));
        BookmarkSyncApplyBody body = applyBody(revision, List.of(folder));
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));
        doAnswer(invocation -> {
            Bookmark value = invocation.getArgument(0);
            if (value.getBookmarkId() == null) {
                value.setBookmarkId(14);
            }
            return null;
        }).when(bookmarkDao).insertOne(any());
        doAnswer(invocation -> {
            BookmarkSyncItemPo mapping = invocation.getArgument(0);
            mapping.setId(4L);
            return 1;
        }).when(itemDao).insert(any(BookmarkSyncItemPo.class));

        BookmarkSyncApplyVo result = service.apply(7, body);

        assertEquals(1, result.getTree().size());
        assertEquals(2, result.getTree().get(0).getChildren().size());
        assertEquals(14, result.getTree().get(0).getChildren().get(1).getAppId());
        verify(bookmarkDao).editBookmark(appFolder);
        verify(bookmarkDao).editBookmark(child);
        verify(bookmarkDao).insertOne(any(Bookmark.class));
        verify(bookmarkDao).deleteUserBookmark(7, List.of(13));
        verify(itemDao).insert(any(BookmarkSyncItemPo.class));
        verify(itemDao, never()).deleteById(4L);
        verify(userApi).versionPlus(7);
    }

    @Test
    void rejectsStaleRevisionWithoutMutations() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark child = bookmark(11, ".10", "书签", "https://example.com", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(child));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        BookmarkSyncApplyBody body = applyBody("stale", List.of(appBookmark(11, null, "书签", "https://example.com")));

        CustomException error = assertThrows(CustomException.class, () -> service.apply(7, body));

        assertEquals("应用书签已在其他位置更新，请重新同步", error.getMessage());
        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).insertOne(any());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void rejectsRevisionWhenLockedReadSeesANewerApplicationEdit() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark before = bookmark(11, ".10", "编辑前", "https://example.com", 1);
        Bookmark after = bookmark(11, ".10", "已并发修改", "https://example.com", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(before));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 11, "chrome-11")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of(after));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));

        CustomException error = assertThrows(CustomException.class, () -> service.apply(7,
                applyBody(revision, List.of(appBookmark(11, "chrome-11", "已并发修改", "https://example.com")))));

        assertEquals("应用书签已在其他位置更新，请重新同步", error.getMessage());
        verify(bookmarkDao).getSubtreeByPathForUpdate(7, ".10");
        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).insertOne(any());
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void rejectsApplicationNodeOutsideCurrentRoot() {
        Bookmark root = folder(10, "", "根目录", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));

        CustomException error = assertThrows(CustomException.class, () -> service.apply(7,
                applyBody(revision, List.of(appBookmark(99, "chrome-99", "越界", "https://example.com")))));

        assertEquals("应用书签不在当前同步目录内：99", error.getMessage());
        verify(bookmarkDao, never()).insertOne(any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void rejectsCurrentPathOverlapBeforeReadingOrWritingSubtree() {
        Bookmark selectedRoot = folder(10, ".20", "已移入其他目录对", 1);
        Bookmark ancestorRoot = folder(20, "", "祖先目录对", 1);
        BookmarkSyncPairPo selected = pair();
        BookmarkSyncPairPo ancestor = pair();
        ancestor.setPairId("33333333-3333-4333-8333-333333333333");
        ancestor.setChromeRootId("chrome-ancestor-root");
        ancestor.setAppRootBookmarkId(20);
        when(pairDao.selectByProfileForUpdate(7, PROFILE_ID)).thenReturn(List.of(selected, ancestor));
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(selected);
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(selectedRoot);
        when(bookmarkDao.selectForUpdate(7, 20)).thenReturn(ancestorRoot);

        CustomException error = assertThrows(CustomException.class,
                () -> service.apply(7, applyBody("unused", List.of())));

        assertEquals("同步目录范围重叠，请先移开重叠目录", error.getMessage());
        verify(bookmarkDao, never()).getSubtreeByPathForUpdate(7, ".20.10");
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(itemDao, never()).deleteById(any(java.io.Serializable.class));
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void removesMappingWhenApplicationNodeMovedOutsideSelectedRoot() {
        Bookmark root = folder(10, "", "根目录", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of());
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(9, 99, "chrome-outside")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10")).thenReturn(List.of());
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenReturn(List.of(mapping(9, 99, "chrome-outside")));

        service.apply(7, applyBody(revision, List.of()));

        verify(itemDao).deleteById(9L);
        verify(bookmarkDao, never()).deleteUserBookmark(any(Integer.class), any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void deletesWholeFolderSubtreeInOneMutation() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark obsolete = folder(11, ".10", "待删除目录", 1);
        Bookmark first = bookmark(12, ".10.11", "子书签一", "https://one.example", 1);
        Bookmark second = bookmark(13, ".10.11", "子书签二", "https://two.example", 2);
        Bookmark nested = folder(14, ".10.11", "嵌套目录", 3);
        Bookmark deep = bookmark(15, ".10.11.14", "深层书签", "https://deep.example", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10"))
                .thenReturn(List.of(obsolete, first, second, nested, deep));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 11, "chrome-11"),
                mapping(2, 12, "chrome-12"), mapping(3, 13, "chrome-13"),
                mapping(4, 14, "chrome-14"), mapping(5, 15, "chrome-15")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenReturn(List.of(obsolete, first, second, nested, deep));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));

        service.apply(7, applyBody(revision, List.of()));

        verify(bookmarkDao).deleteUserBookmark(7, List.of(11, 12, 13, 14, 15));
        verify(userApi).versionPlus(7);
    }

    @Test
    void movesChildBeforeDeletingItsOldFolder() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark oldFolder = folder(11, ".10", "旧目录", 1);
        Bookmark child = bookmark(12, ".10.11", "子书签", "https://example.com", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(oldFolder, child));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 11, "chrome-11"), mapping(2, 12, "chrome-12")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));

        service.apply(7, applyBody(revision,
                List.of(appBookmark(12, "chrome-12", "子书签", "https://example.com"))));

        verify(bookmarkDao).updatePathAndSort(7, 12, ".10", 1);
        verify(bookmarkDao).deleteUserBookmark(7, List.of(11));
        verify(userApi).versionPlus(7);
    }

    @Test
    void rediscoversLostResponseMappingByChromeIdWithoutDuplicating() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark child = bookmark(12, ".10", "书签", "https://example.com", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(child));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 12, "chrome-12")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));

        BookmarkSyncApplyVo result = service.apply(7, applyBody(revision,
                List.of(applyBookmark(null, "chrome-12", "书签", "https://example.com"))));

        assertEquals(12, result.getTree().get(0).getAppId());
        verify(bookmarkDao, never()).insertOne(any());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void persistsPreviouslyCopiedChromeAssociation() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark child = bookmark(12, ".10", "书签", "https://example.com", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(child));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of());
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));
        BookmarkSyncApplyBody body = applyBody(revision,
                List.of(appBookmark(12, null, "书签", "https://example.com")));
        BookmarkSyncCopyBody copy = new BookmarkSyncCopyBody();
        copy.setAppBookmarkId(12);
        copy.setChromeId("chrome-12");
        copy.setChromeParentId("chrome-root");
        body.setCopyAssociations(List.of(copy));

        BookmarkSyncApplyVo result = service.apply(7, body);

        assertEquals("chrome-12", result.getTree().get(0).getChromeId());
        ArgumentCaptor<BookmarkSyncItemPo> captor = ArgumentCaptor.forClass(BookmarkSyncItemPo.class);
        verify(itemDao).insert(captor.capture());
        assertEquals(12, captor.getValue().getAppBookmarkId());
        assertEquals("chrome-12", captor.getValue().getChromeId());
        verify(userApi, never()).versionPlus(7);
    }

    @Test
    void identicalApplyDoesNotBumpApplicationVersion() {
        Bookmark root = folder(10, "", "根目录", 1);
        Bookmark child = bookmark(12, ".10", "书签", "https://example.com", 1);
        when(pairDao.selectByPairId(PAIR_ID)).thenReturn(pair());
        when(bookmarkDao.selectByUserAndId(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPath(7, ".10")).thenReturn(List.of(child));
        when(itemDao.selectByPairId(PAIR_ID)).thenReturn(List.of(mapping(1, 12, "chrome-12")));
        String revision = service.getState(7, PAIR_ID, PROFILE_ID).getRevision();
        when(bookmarkDao.selectForUpdate(7, 10)).thenReturn(root);
        when(bookmarkDao.getSubtreeByPathForUpdate(7, ".10"))
                .thenAnswer(invocation -> bookmarkDao.getSubtreeByPath(7, ".10"));
        when(itemDao.selectByPairIdForUpdate(PAIR_ID))
                .thenAnswer(invocation -> itemDao.selectByPairId(PAIR_ID));

        service.apply(7, applyBody(revision,
                List.of(appBookmark(12, "chrome-12", "书签", "https://example.com"))));

        verify(bookmarkDao, never()).editBookmark(any());
        verify(bookmarkDao, never()).updatePathAndSort(any(Integer.class), any(Integer.class), any(), any(Integer.class));
        verify(userApi, never()).versionPlus(7);
    }

    private static BookmarkSyncApplyBody applyBody(String revision, List<BookmarkSyncApplyNodeBody> tree) {
        BookmarkSyncApplyBody body = new BookmarkSyncApplyBody();
        body.setPairId(PAIR_ID);
        body.setProfileUuid(PROFILE_ID);
        body.setRevision(revision);
        body.setOperationId(OPERATION_ID);
        body.setTree(tree);
        return body;
    }

    private static BookmarkSyncApplyNodeBody appBookmark(int appId, String chromeId, String title, String url) {
        BookmarkSyncApplyNodeBody body = applyBookmark(appId, chromeId, title, url);
        return body;
    }

    private static BookmarkSyncApplyNodeBody applyBookmark(Integer appId, String chromeId, String title, String url) {
        BookmarkSyncApplyNodeBody body = new BookmarkSyncApplyNodeBody();
        body.setAppId(appId);
        body.setChromeId(chromeId);
        body.setTitle(title);
        body.setUrl(url);
        body.setChildren(new ArrayList<>());
        return body;
    }

    private static BookmarkSyncApplyNodeBody applyFolder(Integer appId, String chromeId, String title,
            List<BookmarkSyncApplyNodeBody> children) {
        BookmarkSyncApplyNodeBody body = new BookmarkSyncApplyNodeBody();
        body.setAppId(appId);
        body.setChromeId(chromeId);
        body.setTitle(title);
        body.setChildren(children);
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

    private static BookmarkSyncItemPo mapping(long id, int appBookmarkId, String chromeId) {
        BookmarkSyncItemPo item = new BookmarkSyncItemPo();
        item.setId(id);
        item.setPairId(PAIR_ID);
        item.setAppBookmarkId(appBookmarkId);
        item.setChromeId(chromeId);
        return item;
    }
}
