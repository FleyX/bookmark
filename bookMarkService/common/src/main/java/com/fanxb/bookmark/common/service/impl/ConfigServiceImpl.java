package com.fanxb.bookmark.common.service.impl;

import cn.hutool.core.io.FileUtil;
import com.fanxb.bookmark.common.constant.CommonConstant;
import com.fanxb.bookmark.common.constant.RedisConstant;
import com.fanxb.bookmark.common.dao.GlobalConfigDao;
import com.fanxb.bookmark.common.entity.po.GlobalConfigPo;
import com.fanxb.bookmark.common.entity.vo.GlobalConfigVo;
import com.fanxb.bookmark.common.service.ConfigService;
import com.fanxb.bookmark.common.util.HttpUtil;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import jakarta.annotation.PostConstruct;
import lombok.extern.slf4j.Slf4j;
import okhttp3.Request;
import okhttp3.Response;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.io.Resource;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

/**
 * @author fanxb
 * @date 2021-09-15-下午9:59
 */
@Service
@Slf4j
public class ConfigServiceImpl implements ConfigService {

    private static final Pattern PLUGIN_VERSION_PATTERN = Pattern.compile("(?:0|[1-9]\\d{0,4})(?:\\.(?:0|[1-9]\\d{0,4})){0,3}");

    private final StringRedisTemplate stringRedisTemplate;
    private final GlobalConfigDao globalConfigDao;
    private final ObjectMapper objectMapper;
    private final Resource releaseVersionResource;
    /**
     * 打包进 common 的发布插件版本，随构建产生，覆盖数据库中的历史值
     */
    private String pluginVersion;

    @PostConstruct
    public void init() {
        this.pluginVersion = loadPluginVersion();
        //初始化bing 图
        getCacheBingImg();
    }

    @Autowired
    public ConfigServiceImpl(StringRedisTemplate stringRedisTemplate, GlobalConfigDao globalConfigDao,
                             ObjectMapper objectMapper,
                             @Value("classpath:/release/version.json") Resource releaseVersionResource) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.globalConfigDao = globalConfigDao;
        this.objectMapper = objectMapper;
        this.releaseVersionResource = releaseVersionResource;
    }

    @Value("${bing.host}")
    private String bingHost;
    @Value("${bing.onePic}")
    private String bingUrl;
    @Value("${OAuth.github.clientId:}")
    private String githubClientId = "";

    @Override
    public GlobalConfigVo getGlobalConfig() {
        List<GlobalConfigPo> pos = globalConfigDao.selectByMap(Collections.emptyMap());
        Map<String, String> map = pos.stream().collect(Collectors.toMap(GlobalConfigPo::getCode, GlobalConfigPo::getValue));
        //插件版本以打包的发布资源为准，数据库存的是历史值
        map.put("pluginVersion", pluginVersion);
        map.put("githubClientId", githubClientId);
        GlobalConfigVo vo = new GlobalConfigVo();
        vo.setBingImgSrc(getCacheBingImg());
        vo.setMap(map);
        return vo;
    }

    @Override
    public String getCacheBingImg() {
        String str = stringRedisTemplate.opsForValue().get(RedisConstant.BING_IMG);
        if (str != null) {
            return str;
        }
        str = getBingImg();
        stringRedisTemplate.opsForValue().set(RedisConstant.BING_IMG, str, 2, TimeUnit.HOURS);
        return str;
    }

    /**
     * 从打包进 classpath 的发布资源读取插件版本，缺失或无效时说明发布资源问题并启动失败，避免返回历史错误版本
     *
     * @author fanxb
     */
    private String loadPluginVersion() {
        JsonNode root;
        try (InputStream in = releaseVersionResource.getInputStream()) {
            root = objectMapper.readTree(in);
        } catch (IOException e) {
            throw new IllegalStateException("无法读取插件发布版本资源 classpath:/release/version.json", e);
        }
        JsonNode field = root == null ? null : root.get("pluginVersion");
        if (field == null || !field.isTextual() || !isValidPluginVersion(field.textValue())) {
            throw new IllegalStateException("发布资源 classpath:/release/version.json 中缺少有效的 pluginVersion");
        }
        return field.textValue();
    }

    private boolean isValidPluginVersion(String version) {
        if (!PLUGIN_VERSION_PATTERN.matcher(version).matches()) {
            return false;
        }
        int[] parts = Arrays.stream(version.split("\\.")).mapToInt(Integer::parseInt).toArray();
        return Arrays.stream(parts).anyMatch(part -> part > 0) && Arrays.stream(parts).allMatch(part -> part <= 65535);
    }

    private String getBingImg() {
        try {
            log.info("[getBingImg]start");
            ObjectNode bingObj = HttpUtil.getObj(bingHost + bingUrl, null, false);
            String path = bingObj.get("images").get(0).get("url").asText();
            String picUrl = bingHost + path;
            Request request = new Request.Builder().url(picUrl).build();
            try (Response res = HttpUtil.getClient(false).newCall(request).execute()) {
                byte[] bytes = res.body().bytes();
                String filePath = CommonConstant.fileSavePath + "/files/public/bing.jpg";
                File file = FileUtil.writeBytes(bytes, filePath);
                log.info(file.getAbsolutePath());
            } catch (Exception e) {
                log.error("获取bing每日一图错误：{}", e.getLocalizedMessage(), e);
            }
        } catch (Exception e) {
            log.error("获取bing每日一图错误：{}", e.getLocalizedMessage(), e);
        }
        return "/files/public/bing.jpg";
    }


}
