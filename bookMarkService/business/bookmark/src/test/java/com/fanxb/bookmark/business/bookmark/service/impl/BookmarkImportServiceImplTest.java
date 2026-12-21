package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.api.UserApi;
import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.HostIconDao;
import com.fanxb.bookmark.business.bookmark.service.PinYinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.mockito.ArgumentCaptor;
import org.mockito.Captor;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.mock.web.MockMultipartFile;
import org.springframework.transaction.support.TransactionSynchronizationManager;

import java.nio.charset.StandardCharsets;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.Mockito.*;

/**
 * 书签文件校验、重复项匹配和写入顺序
 *
 * @author Codex
 */
@ExtendWith(MockitoExtension.class)
class BookmarkImportServiceImplTest {
    @Mock
    private BookmarkDao bookmarkDao;
    @Mock
    private HostIconDao hostIconDao;
    @Mock
    private UserApi userApi;
    @Mock
    private PinYinService pinYinService;
    @InjectMocks
    private BookmarkServiceImpl service;
    @Captor
    private ArgumentCaptor<List<Bookmark>> inserted;

    @BeforeEach
    void setUp() {
        TransactionSynchronizationManager.initSynchronization();
    }

    @AfterEach
    void tearDown() {
        TransactionSynchronizationManager.clearSynchronization();
    }

    private MockMultipartFile html(String text) {
        return new MockMultipartFile("file", "bookmarks.html", "text/html", text.getBytes(StandardCharsets.UTF_8));
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "garbage", "<dl></dl>", "<dl><dt><a href='a'>a</a>",
            "<dl><dt><a href='a'>a</a><dt><a>b</a></dl>", "<dl><dt><h3>broken</h3></dl>",
            "<dl><dt><a href='u'>unclosed</dl>", "<dl><dt><a href='u'>first</a><dt><div>bad</div></dl>"})
    void malformedDocumentsDoNotWriteEvenValidPrefixes(String input) {
        assertThrows(CustomException.class, () -> service.parseBookmarkFile(7, html(input), ""));
        verifyNoInteractions(bookmarkDao, pinYinService, userApi, hostIconDao);
        assertTrue(TransactionSynchronizationManager.getSynchronizations().isEmpty());
    }

    @Test
    void preserveEveryOccurrenceAndKeepNamesAndUrlsIntact() throws Exception {
        String input = """
                <DL><p><DT><H3>同名</H3>
                <DD>描述
                <DL><p><DT><A HREF="u?a=1&amp;b=2">  甲  &amp; 🐋 </A>
                <DD>注释
                <DT><A HREF="u?a=1&amp;b=2">  甲  &amp; 🐋 </A>
                <DT><A HREF="other">  甲  &amp; 🐋 </A>
                <HR></DL><p></DL><p>
                """;
        when(bookmarkDao.getListByUserIdAndPath(7, "")).thenReturn(List.of(new Bookmark(7, "", "同名", "u", "", 1, 8)));
        when(pinYinService.changeBookmark(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(pinYinService.changeBookmarks(anyList())).thenAnswer(invocation -> invocation.getArgument(0));
        doAnswer(call -> {
            Bookmark folder = call.getArgument(0);
            assertEquals(9, folder.getSort());
            folder.setBookmarkId(15);
            return null;
        }).when(bookmarkDao).insertOne(any());

        service.parseBookmarkFile(7, html(input), "");

        verify(bookmarkDao).insertImportedLinks(inserted.capture());
        List<Bookmark> links = inserted.getValue();
        assertEquals(List.of("u?a=1&b=2", "u?a=1&b=2", "other"), links.stream().map(Bookmark::getUrl).toList());
        assertEquals(List.of(1, 2, 3), links.stream().map(Bookmark::getSort).toList());
        assertTrue(links.stream().allMatch(link -> ".15".equals(link.getPath()) && "  甲  & 🐋 ".equals(link.getName())));
        verify(userApi).versionPlus(7);
        assertEquals(1, TransactionSynchronizationManager.getSynchronizations().size());
    }

    @Test
    void repeatedImportConsumesEachExistingRecordOnlyOnce() throws Exception {
        String link = "<dt><a href='u'>书签</a>";
        Bookmark existing = new Bookmark(7, "", "书签", "u", "", 1, 10);
        when(bookmarkDao.getListByUserIdAndPath(7, "")).thenReturn(List.of(existing)).thenReturn(List.of(existing, existing));
        when(pinYinService.changeBookmarks(anyList())).thenAnswer(invocation -> invocation.getArgument(0));

        for (int i = 0; i < 2; i++) {
            service.parseBookmarkFile(7, html("<dl>" + link.repeat(2) + "</dl>"), "");
        }

        verify(bookmarkDao).insertImportedLinks(inserted.capture());
        assertEquals(1, inserted.getValue().size());
        assertEquals(11, inserted.getValue().getFirst().getSort());
        verify(bookmarkDao, never()).updateSearchKeyBatch(any());
    }

    @Test
    void deletedTargetFolderDoesNotCreateOrphans() {
        assertThrows(CustomException.class, () -> service.parseBookmarkFile(7, html("<dl><dt><a href='u'>x</a></dl>"), ".9"));
        verify(bookmarkDao).selectForUpdate(7, 9);
        verifyNoMoreInteractions(bookmarkDao);
        verifyNoInteractions(userApi, pinYinService, hostIconDao);
    }
}
