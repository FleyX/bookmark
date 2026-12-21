package com.fanxb.bookmark.common.service.impl;

import com.fanxb.bookmark.common.constant.RedisConstant;
import com.fanxb.bookmark.common.dao.GlobalConfigDao;
import com.fanxb.bookmark.common.entity.po.GlobalConfigPo;
import com.fanxb.bookmark.common.entity.vo.GlobalConfigVo;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.core.io.ByteArrayResource;
import org.springframework.core.io.ClassPathResource;
import org.springframework.core.io.Resource;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.test.util.ReflectionTestUtils;

import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.when;

/**
 * 类功能简述：全局配置服务单测，重点核对旧插件通过原接口读取发布版本
 *
 * @author fanxb
 */
@ExtendWith(MockitoExtension.class)
class ConfigServiceImplTest {

    private static final String BING_IMG = "/files/public/bing.jpg";

    @Mock
    private StringRedisTemplate stringRedisTemplate;
    @Mock
    private GlobalConfigDao globalConfigDao;
    @Mock
    private ValueOperations<String, String> valueOperations;

    private ConfigServiceImpl buildService(String versionJson, List<GlobalConfigPo> pos) {
        when(globalConfigDao.selectByMap(Collections.emptyMap())).thenReturn(pos);
        when(stringRedisTemplate.opsForValue()).thenReturn(valueOperations);
        when(valueOperations.get(RedisConstant.BING_IMG)).thenReturn(BING_IMG);
        ConfigServiceImpl service = newService(versionJson);
        service.init();
        return service;
    }

    private ConfigServiceImpl newService(String versionJson) {
        Resource resource = new ByteArrayResource(versionJson.getBytes(StandardCharsets.UTF_8));
        return new ConfigServiceImpl(stringRedisTemplate, globalConfigDao, new ObjectMapper(), resource);
    }

    private GlobalConfigPo po(String code, String value) {
        GlobalConfigPo po = new GlobalConfigPo();
        po.setCode(code);
        po.setValue(value);
        return po;
    }

    @Test
    void getGlobalConfig用打包版本覆盖数据库旧值并保留其他配置() {
        List<GlobalConfigPo> pos = List.of(po("pluginVersion", "0.1"), po("otherKey", "otherValue"));
        ConfigServiceImpl service = buildService("{\"appVersion\":\"1.5\",\"pluginVersion\":\"1.1\"}", pos);
        ReflectionTestUtils.setField(service, "githubClientId", "site-client");
        GlobalConfigVo vo = service.getGlobalConfig();
        assertEquals("site-client", vo.getMap().get("githubClientId"));
        assertEquals("1.1", vo.getMap().get("pluginVersion"));
        assertEquals("otherValue", vo.getMap().get("otherKey"));
        assertEquals(BING_IMG, vo.getBingImgSrc());
    }

    @Test
    void getGlobalConfig数据库没有版本键时使用打包版本() {
        List<GlobalConfigPo> pos = List.of(po("otherKey", "otherValue"));
        ConfigServiceImpl service = buildService("{\"appVersion\":\"1.5\",\"pluginVersion\":\"1.1\"}", pos);
        GlobalConfigVo vo = service.getGlobalConfig();
        assertEquals("1.1", vo.getMap().get("pluginVersion"));
        assertEquals("otherValue", vo.getMap().get("otherKey"));
    }

    @Test
    void getGlobalConfig无数据库记录时仍返回发布版本() {
        ConfigServiceImpl service = buildService("{\"pluginVersion\":\"2.0\"}", List.of());
        assertEquals("2.0", service.getGlobalConfig().getMap().get("pluginVersion"));
    }

    @Test
    void 多个发布版本各自生效() {
        ConfigServiceImpl a = buildService("{\"pluginVersion\":\"1.1\"}", List.of());
        assertEquals("1.1", a.getGlobalConfig().getMap().get("pluginVersion"));
        ConfigServiceImpl b = buildService("{\"pluginVersion\":\"1.2\"}", List.of());
        assertEquals("1.2", b.getGlobalConfig().getMap().get("pluginVersion"));
    }

    @Test
    void 版本缺失或无效时启动失败() {
        assertThrows(IllegalStateException.class, newService("{}")::init);
        assertThrows(IllegalStateException.class, newService("{\"pluginVersion\":\"\"}")::init);
        assertThrows(IllegalStateException.class, newService("{\"pluginVersion\":\"  \"}")::init);
        assertThrows(IllegalStateException.class, newService("{\"pluginVersion\":1.2}")::init);
        assertThrows(IllegalStateException.class, newService("{\"pluginVersion\":\"1.65536\"}")::init);
    }

    @Test
    void 非法json启动失败() {
        assertThrows(IllegalStateException.class, newService("not-a-json")::init);
    }

    @Test
    void 启动失败信息说明发布资源问题() {
        Resource resource = new ClassPathResource("missing-version.json");
        ConfigServiceImpl service = new ConfigServiceImpl(stringRedisTemplate, globalConfigDao,
                new ObjectMapper(), resource);
        IllegalStateException e = assertThrows(IllegalStateException.class, service::init);
        assertTrue(e.getMessage().contains("release/version.json"));
    }
}
