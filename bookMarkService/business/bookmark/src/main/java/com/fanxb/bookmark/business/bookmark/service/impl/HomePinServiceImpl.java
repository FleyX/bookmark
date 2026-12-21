package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.business.bookmark.dao.BookmarkDao;
import com.fanxb.bookmark.business.bookmark.dao.PinBookmarkDao;
import com.fanxb.bookmark.business.bookmark.entity.po.PInBookmarkPo;
import com.fanxb.bookmark.business.bookmark.entity.vo.HomePinItemVo;
import com.fanxb.bookmark.business.bookmark.service.HomePinService;
import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.UserContextHolder;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.stream.Collectors;

/**
 * @author fanxb
 */
@Service
@Slf4j
public class HomePinServiceImpl implements HomePinService {

    private final PinBookmarkDao pinBookmarkDao;
    private final BookmarkDao bookmarkDao;

    @Autowired
    public HomePinServiceImpl(PinBookmarkDao pinBookmarkDao, BookmarkDao bookmarkDao) {
        this.pinBookmarkDao = pinBookmarkDao;
        this.bookmarkDao = bookmarkDao;
    }

    /**
     * 首页固定书签最大数量
     */
    private static final int MAX_PIN = 20;


    @Override
    public List<HomePinItemVo> getHomePinList() {
        List<HomePinItemVo> res = new ArrayList<>(MAX_PIN);
        if (UserContextHolder.get() != null) {
            res.addAll(pinBookmarkDao.selectUserPin(UserContextHolder.get().getUserId()));
            if (res.size() < MAX_PIN - 1) {
                //需要从取到的书签数据中排除已经固定到首页的数据
                Set<Integer> existBookmark = res.stream().map(HomePinItemVo::getBookmarkId).collect(Collectors.toSet());
                List<Bookmark> bookmarks = bookmarkDao.selectPopular(UserContextHolder.get().getUserId(), MAX_PIN - 1);
                res.addAll(bookmarks.stream().filter(item -> !existBookmark.contains(item.getBookmarkId())).limit(MAX_PIN - res.size() - 1)
                        .map(item -> new HomePinItemVo(null, item.getBookmarkId(), item.getName(), item.getUrl(), item.getIcon())).collect(Collectors.toList()));
            }
        }
        return res;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public PInBookmarkPo addOne(PInBookmarkPo po) {
        int userId = UserContextHolder.get().getUserId();
        Bookmark bookmark = bookmarkDao.selectForUpdate(userId, po.getBookmarkId());
        if (bookmark == null || bookmark.getType() != Bookmark.BOOKMARK_TYPE || pinBookmarkDao.lockOwner(userId) == null) {
            throw new CustomException("书签不存在或无法固定");
        }
        List<HomePinItemVo> pins = pinBookmarkDao.selectUserPin(userId);
        if (pins.stream().anyMatch(item -> item.getBookmarkId() == po.getBookmarkId())) {
            throw new CustomException("书签已固定");
        }
        if (pins.size() >= MAX_PIN) {
            throw new CustomException("最多固定" + MAX_PIN + "个书签");
        }
        po.setId(0);
        po.setUserId(userId);
        po.setCreateDate(System.currentTimeMillis());
        po.setSort(pinBookmarkDao.getUserMaxSort(userId) + 1);
        pinBookmarkDao.insert(po);
        return po;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void delete(int id) {
        pinBookmarkDao.deleteOwned(UserContextHolder.get().getUserId(), id);
    }

}
