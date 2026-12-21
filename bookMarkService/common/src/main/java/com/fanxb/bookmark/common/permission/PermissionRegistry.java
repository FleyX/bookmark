package com.fanxb.bookmark.common.permission;

import lombok.extern.slf4j.Slf4j;
import org.springframework.core.io.ClassPathResource;
import org.springframework.stereotype.Component;
import org.springframework.util.AntPathMatcher;
import org.springframework.util.StringUtils;
import org.yaml.snakeyaml.Yaml;

import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * 类功能简述：公共 URL 与管理员 URL 注册表
 * 类功能详述：启动时读取 classpath:permissions.yml，缺失、格式非法或冲突时直接启动失败
 *
 * @author fanxb
 */
@Component
@Slf4j
public class PermissionRegistry {

    private static final AntPathMatcher MATCHER = new AntPathMatcher();

    private static final Set<String> HTTP_METHODS = Set.of("GET", "POST", "PUT", "DELETE", "PATCH");

    private static final Set<String> CONFIG_SECTIONS = Set.of("public", "admin");

    private static final String CONFIG_FILE = "permissions.yml";

    private final List<String> publicPatterns;

    private final List<String> adminPatterns;

    public PermissionRegistry() {
        this(loadConfigText());
    }

    PermissionRegistry(String yamlText) {
        Map<?, ?> root = new Yaml().load(yamlText);
        if (root == null) {
            throw new IllegalStateException("权限注册表文件内容为空：" + CONFIG_FILE);
        }
        validateSections(root);
        this.publicPatterns = List.copyOf(parsePatterns(root.get("public"), "public"));
        this.adminPatterns = List.copyOf(parsePatterns(root.get("admin"), "admin"));
        validateConflict();
        log.info("权限注册表加载完成，公共URL:{}，管理员URL:{}", publicPatterns.size(), adminPatterns.size());
    }

    /**
     * 免登录的 URL 匹配模式列表
     *
     * @return java.util.List<java.lang.String>
     * @author fanxb
     */
    public List<String> getPublicPatterns() {
        return publicPatterns;
    }

    /**
     * 判断请求是否为管理员 URL
     *
     * @param resourceKey 请求资源，格式 METHOD:路径
     * @return boolean
     * @author fanxb
     */
    public boolean isAdmin(String resourceKey) {
        return matchAny(adminPatterns, resourceKey);
    }

    private boolean matchAny(List<String> patterns, String resourceKey) {
        return patterns.stream().anyMatch(pattern -> MATCHER.match(pattern, resourceKey));
    }

    private void validateConflict() {
        Set<String> allPatterns = new HashSet<>(publicPatterns);
        for (String publicPattern : publicPatterns) {
            for (String adminPattern : adminPatterns) {
                if (MATCHER.match(publicPattern, adminPattern) || MATCHER.match(adminPattern, publicPattern)) {
                    throw new IllegalStateException("权限注册表公共URL与管理员URL冲突：" + publicPattern + " / " + adminPattern);
                }
            }
        }
        for (String adminPattern : adminPatterns) {
            if (!allPatterns.add(adminPattern)) {
                throw new IllegalStateException("权限注册表管理员URL重复：" + adminPattern);
            }
        }
    }

    private static void validateSections(Map<?, ?> root) {
        for (Object key : root.keySet()) {
            if (!(key instanceof String section) || !CONFIG_SECTIONS.contains(section)) {
                throw new IllegalStateException("权限注册表存在未知配置段：" + key);
            }
        }
        for (String section : CONFIG_SECTIONS) {
            if (!root.containsKey(section)) {
                throw new IllegalStateException("权限注册表缺少配置段：" + section);
            }
        }
    }

    private static List<String> parsePatterns(Object node, String section) {
        if (!(node instanceof List<?> list)) {
            throw new IllegalStateException("权限注册表 " + section + " 段格式非法，应为列表");
        }
        List<String> res = new ArrayList<>(list.size());
        Set<String> exists = new HashSet<>();
        for (Object item : list) {
            if (item == null || !StringUtils.hasText(item.toString())) {
                throw new IllegalStateException("权限注册表 " + section + " 段存在空值");
            }
            String code = item.toString();
            checkCodeFormat(code, section);
            if (!exists.add(code)) {
                throw new IllegalStateException("权限注册表" + section + "URL重复：" + code);
            }
            res.add(code);
        }
        return res;
    }

    private static void checkCodeFormat(String code, String section) {
        int index = code.indexOf(':');
        if (index <= 0) {
            throw new IllegalStateException("权限注册表" + section + "URL格式非法：" + code);
        }
        String method = code.substring(0, index);
        String path = code.substring(index + 1);
        if (!HTTP_METHODS.contains(method) || !path.startsWith("/")) {
            throw new IllegalStateException("权限注册表" + section + "URL格式非法：" + code);
        }
    }

    private static String loadConfigText() {
        try (InputStream inputStream = new ClassPathResource(CONFIG_FILE).getInputStream()) {
            return new String(inputStream.readAllBytes(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            throw new IllegalStateException("读取权限注册表文件失败：" + CONFIG_FILE, e);
        }
    }
}
