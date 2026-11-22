ALTER TABLE `bookmark`.`bookmark_sync_pair`
    ADD COLUMN `lastOperationId` varchar(36) CHARACTER SET ascii COLLATE ascii_bin NULL COMMENT '最近一次已提交的操作UUID' AFTER `appRootBookmarkId`,
    ADD COLUMN `lastOperationAcceptedAt` bigint NULL COMMENT '最近一次操作接受时间' AFTER `lastOperationId`,
    ADD COLUMN `lastOperationResult` longtext NULL COMMENT '最近一次已接受操作的状态投影JSON' AFTER `lastOperationAcceptedAt`;
