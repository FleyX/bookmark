package com.fanxb.bookmark.common.permission;

import org.junit.jupiter.api.Test;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

/**
 * 类功能简述：公共 URL 与管理员 URL 注册表单测
 *
 * @author fanxb
 */
class PermissionRegistryTest {

    private static final String NORMAL_CONFIG = """
            public:
              - "PUT:/user"
              - "GET:/home/pin"
            admin:
              - "GET:/user/manage/page"
              - "POST:/user/manage/*"
            """;

    @Test
    void testParseNormal() {
        PermissionRegistry registry = new PermissionRegistry(NORMAL_CONFIG);

        assertEquals(List.of("PUT:/user", "GET:/home/pin"), registry.getPublicPatterns());
        assertTrue(registry.isAdmin("GET:/user/manage/page"));
        assertTrue(registry.isAdmin("POST:/user/manage/admin"));
        assertFalse(registry.isAdmin("GET:/user/currentUserInfo"));
    }

    @Test
    void testMissingSectionFails() {
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                public:
                  - "PUT:/user"
                """));
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                admin:
                  - "GET:/user/manage/page"
                """));
    }

    @Test
    void testDuplicateUrlFails() {
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                public:
                  - "PUT:/user"
                  - "PUT:/user"
                admin:
                  - "GET:/user/manage/page"
                """));
    }

    @Test
    void testInvalidUrlFormatFails() {
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                public:
                  - "FOO:/user"
                admin:
                  - "GET:/user/manage/page"
                """));
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                public:
                  - "GET:user"
                admin:
                  - "GET:/user/manage/page"
                """));
    }

    @Test
    void testPublicAdminConflictFails() {
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                public:
                  - "GET:/user/manage/*"
                admin:
                  - "GET:/user/manage/page"
                """));
    }

    @Test
    void testUnknownSectionFails() {
        assertThrows(IllegalStateException.class, () -> new PermissionRegistry("""
                public: []
                admin: []
                permissions: []
                """));
    }
}
