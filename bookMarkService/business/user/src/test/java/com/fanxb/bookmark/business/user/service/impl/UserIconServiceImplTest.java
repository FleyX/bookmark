package com.fanxb.bookmark.business.user.service.impl;

import com.fanxb.bookmark.business.api.BookmarkApi;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.common.entity.UserContext;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.service.UserStateService;
import com.fanxb.bookmark.common.util.FileUtil;
import com.fanxb.bookmark.common.util.UserContextHolder;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.web.multipart.MultipartFile;

import java.nio.file.Path;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.*;

/** @author fanxb */
@ExtendWith(MockitoExtension.class)
class UserIconServiceImplTest {
    @Mock
    private UserDao dao;
    @Mock
    private StringRedisTemplate redis;
    @Mock
    private BookmarkApi bookmarkApi;
    @Mock
    private UserStateService userStateService;
    @InjectMocks
    private UserServiceImpl users;

    @AfterEach
    void clear() {
        UserContextHolder.remove();
    }

    @Test
    void avatarUsesRelativePublicUrlAndChecksSize() throws Exception {
        UserContext context = new UserContext();
        context.setUserId(2);
        UserContextHolder.set(context);
        MultipartFile file = mock(MultipartFile.class);
        when(file.getSize()).thenReturn(204801L, 32L);
        when(file.getOriginalFilename()).thenReturn("image.png");
        assertThrows(CustomException.class, () -> users.updateIcon(file));
        verifyNoInteractions(dao);
        try (var ignored = mockStatic(FileUtil.class)) {
            String url = users.updateIcon(file);
            verify(file).transferTo(any(Path.class));
            assertTrue(url.startsWith("/files/public/icon/2."));
            verify(dao).updateUserIcon(2, url);
        }
    }
}
