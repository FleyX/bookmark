package com.fanxb.bookmark.business.user.vo;

import jakarta.validation.Validation;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;

/**
 * @author fanxb
 */
class UserResetPasswordBodyTest {
    @Test
    void resetAcceptsOnlyPasswordsUsableOnLoginPage() {
        try (var factory = Validation.buildDefaultValidatorFactory()) {
            var validator = factory.getValidator();
            UserResetPasswordBody body = new UserResetPasswordBody();
            body.setUserId(7);
            for (String value : new String[]{"abc1_", "a".repeat(19), "abc123?"}) {
                body.setPassword(value);
                assertEquals(1, validator.validate(body).size());
            }
            for (String value : new String[]{"abc12_", "b".repeat(18)}) {
                body.setPassword(value);
                assertEquals(0, validator.validate(body).size());
            }
        }
    }
}
