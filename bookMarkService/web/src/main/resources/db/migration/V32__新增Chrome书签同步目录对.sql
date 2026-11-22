CREATE TABLE `bookmark`.`bookmark_sync_pair`
(
    `id`                bigint unsigned NOT NULL AUTO_INCREMENT,
    `pairId`            varchar(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '插件生成的稳定配对UUID',
    `userId`            int(10) unsigned NOT NULL COMMENT '账号id',
    `profileUuid`       varchar(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '插件生成的配置文件UUID',
    `chromeRootId`      varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT 'Chrome目录id',
    `appRootBookmarkId` int(10) unsigned NOT NULL COMMENT '应用目录bookmarkId',
    `createTime`        bigint NOT NULL COMMENT '创建时间',
    `updateTime`        bigint NOT NULL COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `bookmark_sync_pair_pairId_unique` (`pairId`),
    UNIQUE KEY `bookmark_sync_pair_profile_chrome_unique` (`userId`, `profileUuid`, `chromeRootId`),
    UNIQUE KEY `bookmark_sync_pair_profile_app_unique` (`userId`, `profileUuid`, `appRootBookmarkId`),
    CONSTRAINT `fk_bookmark_sync_pair_userId` FOREIGN KEY (`userId`) REFERENCES `bookmark`.`user` (`userId`) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci COMMENT = 'Chrome书签同步目录对';

CREATE TABLE `bookmark`.`bookmark_sync_item`
(
    `id`             bigint unsigned NOT NULL AUTO_INCREMENT,
    `pairId`         varchar(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT '同步目录对UUID',
    `appBookmarkId`  int(10) unsigned NOT NULL COMMENT '应用侧bookmarkId',
    `chromeId`       varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT 'Chrome侧节点id',
    `createTime`     bigint NOT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `bookmark_sync_item_pair_app_unique` (`pairId`, `appBookmarkId`),
    UNIQUE KEY `bookmark_sync_item_pair_chrome_unique` (`pairId`, `chromeId`),
    CONSTRAINT `fk_bookmark_sync_item_pairId` FOREIGN KEY (`pairId`) REFERENCES `bookmark`.`bookmark_sync_pair` (`pairId`) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci COMMENT = 'Chrome书签同步条目对应关系';
