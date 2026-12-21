package com.fanxb.bookmark.business.bookmark.consumer;

import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.entity.redis.VisitNumPlus;
import com.fanxb.bookmark.common.util.JsonUtil;
import org.junit.jupiter.api.Test;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

class BookmarkVisitNumPlusConsumerTest {

    private final BookmarkDao bookmarkDao = mock(BookmarkDao.class);
    private final BookmarkVisitNumPlusConsumer consumer = new BookmarkVisitNumPlusConsumer(bookmarkDao);

    @Test
    void dealPassesVisitIdsFromRedisMessageToDao() {
        VisitNumPlus visit = new VisitNumPlus(12, 34);

        consumer.deal(JsonUtil.obj2String(visit));

        verify(bookmarkDao).updateVisitNum(visit);
    }

    @Test
    void dealSkipsMessageWithoutBookmarkId() {
        consumer.deal("{\"userId\":12}");

        verifyNoInteractions(bookmarkDao);
    }
}
