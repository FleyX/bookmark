package com.fanxb.bookmark.common.entity.po;

import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

/**
 * 类功能简述：账号身份和状态只能由服务端设置
 *
 * @author fanxb
 */
class UserTest {

    @Test
    void accountStateIsOnlyExposedInResponses() throws Exception {
        ObjectMapper mapper = new ObjectMapper();
        User user = mapper.readValue("""
                {"username":"example","isAdmin":true,"status":0}
                """, User.class);
        assertEquals("example", user.getUsername());
        assertNull(user.getIsAdmin());
        assertNull(user.getStatus());

        user.setIsAdmin(true);
        user.setStatus(1);
        var response = mapper.valueToTree(user);
        assertTrue(response.get("isAdmin").booleanValue());
        assertEquals(1, response.get("status").intValue());
    }
}
