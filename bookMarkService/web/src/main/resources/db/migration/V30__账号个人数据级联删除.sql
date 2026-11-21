ALTER TABLE `bookmark`
    MODIFY COLUMN `userId` int(10) UNSIGNED NOT NULL COMMENT '所属用户id';

ALTER TABLE `pin_bookmark`
    MODIFY COLUMN `userId` int(10) UNSIGNED NOT NULL COMMENT '用户id';

ALTER TABLE `search_engine`
    MODIFY COLUMN `userId` int(10) UNSIGNED NOT NULL;

ALTER TABLE `user_notify_announce`
    MODIFY COLUMN `userId` int(10) UNSIGNED NOT NULL;

ALTER TABLE `feedback`
    MODIFY COLUMN `userId` int(10) UNSIGNED NULL;

CREATE INDEX `feedback_userId_index`
    ON `feedback` (`userId`);

ALTER TABLE `bookmark`
    ADD CONSTRAINT `fk_bookmark_userId`
        FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE;

ALTER TABLE `pin_bookmark`
    ADD CONSTRAINT `fk_pin_bookmark_userId`
        FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE;

ALTER TABLE `search_engine`
    ADD CONSTRAINT `fk_search_engine_userId`
        FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE;

ALTER TABLE `user_notify_announce`
    ADD CONSTRAINT `fk_user_notify_announce_userId`
        FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE;

ALTER TABLE `feedback`
    ADD CONSTRAINT `fk_feedback_userId`
        FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE SET NULL;
