ALTER TABLE `user`
    ADD COLUMN `isAdmin` tinyint NOT NULL DEFAULT 0 COMMENT '1管理员 0普通用户' AFTER `status`;

CREATE INDEX `adminStatusIndex`
    ON `user` (`isAdmin`, `status`);

DROP TABLE IF EXISTS `role_permission`;
DROP TABLE IF EXISTS `user_role`;
DROP TABLE IF EXISTS `role`;
