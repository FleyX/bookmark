package com.fanxb.bookmark.business.user.service.impl;

import cn.hutool.core.util.StrUtil;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.conditions.update.LambdaUpdateWrapper;
import com.fanxb.bookmark.business.user.dao.SearchEngineDao;
import com.fanxb.bookmark.business.user.dao.UserDao;
import com.fanxb.bookmark.business.user.entity.SearchEngine;
import com.fanxb.bookmark.business.user.service.SearchEngineService;
import com.fanxb.bookmark.common.exception.CustomException;
import com.fanxb.bookmark.common.util.UserContextHolder;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.net.URI;
import java.util.List;

/**
 * @author fanxb
 */
@Service
@RequiredArgsConstructor
public class SearchEngineServiceImpl implements SearchEngineService {
    private final SearchEngineDao searchEngineDao;
    private final UserDao userDao;

    @Override
    public List<SearchEngine> list() {
        return searchEngineDao.selectList(new LambdaQueryWrapper<SearchEngine>().eq(SearchEngine::getUserId, UserContextHolder.get().getUserId()));
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void deleteOne(int id) {
        SearchEngine engine = ownedEngine(id);
        if (engine.getChecked() == 1) {
            throw new CustomException("默认搜索引擎无法删除");
        }
        searchEngineDao.deleteById(id);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void insertOne(SearchEngine body) {
        checkOne(body);
        body.setId(null).setChecked(0).setUserId(UserContextHolder.get().getUserId());
        searchEngineDao.insert(body);

    }

    private void checkOne(SearchEngine body) {
        if (StrUtil.hasBlank(body.getIcon(), body.getUrl(), body.getName())) {
            throw new CustomException("请填写完整");
        }
        if (body.getName().length() > 20 || body.getIcon().length() > 20 || body.getUrl().length() > 500) {
            throw new CustomException("名称、图标最多20个字符，路径最多500个字符");
        }
        if (!body.getUrl().contains("%s")) {
            throw new CustomException("路径中必须包含%s");
        }
        try {
            URI uri = URI.create(body.getUrl().replace("%s", "query"));
            if (uri.getHost() != null && ("https".equalsIgnoreCase(uri.getScheme()) || "http".equalsIgnoreCase(uri.getScheme()))) {
                return;
            }
        } catch (IllegalArgumentException ignored) {
            // 统一提示路径错误
        }
        throw new CustomException("请填写有效的网页搜索地址");
    }

    // 统一加锁，防止并发删除或更换默认项导致账号失去默认引擎。
    private SearchEngine ownedEngine(Integer id) {
        int userId = UserContextHolder.get().getUserId();
        userDao.selectByUserIdForUpdate(userId);
        SearchEngine engine = id == null ? null : searchEngineDao.selectById(id);
        if (engine == null || engine.getUserId() != userId) {
            throw new CustomException("搜索引擎不存在或已删除");
        }
        return engine;
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void editOne(SearchEngine body) {
        checkOne(body);
        SearchEngine engine = ownedEngine(body.getId());
        searchEngineDao.updateById(engine.setIcon(body.getIcon()).setName(body.getName()).setUrl(body.getUrl()));
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void setChecked(Integer id) {
        int userId = UserContextHolder.get().getUserId();
        ownedEngine(id);
        LambdaUpdateWrapper<SearchEngine> update = new LambdaUpdateWrapper<SearchEngine>().set(SearchEngine::getChecked, 0).eq(SearchEngine::getUserId, userId).eq(SearchEngine::getChecked, 1);
        searchEngineDao.update(null, update);
        update = new LambdaUpdateWrapper<SearchEngine>().set(SearchEngine::getChecked, 1).eq(SearchEngine::getId, id).eq(SearchEngine::getUserId, userId);
        searchEngineDao.update(null, update);
    }

    @Override
    @Transactional(rollbackFor = Exception.class)
    public void newUserInit(int userId) {
        searchEngineDao.insert(new SearchEngine().setUserId(userId).setIcon("icon-baidu").setName("百度").setUrl("https://www.baidu.com/s?ie=UTF-8&wd=%s").setChecked(1));
        searchEngineDao.insert(new SearchEngine().setUserId(userId).setIcon("icon-bing").setName("必应").setUrl("https://www.bing.com/search?q=%s").setChecked(0));
        searchEngineDao.insert(new SearchEngine().setUserId(userId).setIcon("icon-google").setName("谷歌").setUrl("https://www.google.com/search?q=%s").setChecked(0));
    }
}
