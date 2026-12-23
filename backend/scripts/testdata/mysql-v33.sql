-- Synthetic V33 source for disposable MySQL 8.0 databases only.
-- Keep the history checksums and saved sync receipts independent of the importer.
-- User 2 owns the pair in sync-replay.json, including a later web edit.
SET NAMES utf8mb4;

CREATE TABLE `flyway_schema_history` (
  `installed_rank` int NOT NULL,
  `version` varchar(50) DEFAULT NULL,
  `description` varchar(200) NOT NULL,
  `type` varchar(20) NOT NULL,
  `script` varchar(1000) NOT NULL,
  `checksum` int DEFAULT NULL,
  `installed_by` varchar(100) NOT NULL,
  `installed_on` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `execution_time` int NOT NULL,
  `success` tinyint(1) NOT NULL,
  PRIMARY KEY (`installed_rank`),
  KEY `flyway_schema_history_s_idx` (`success`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `flyway_schema_history` (`installed_rank`, `version`, `description`, `type`, `script`, `checksum`, `installed_by`, `installed_on`, `execution_time`, `success`) VALUES
  (1,'1','init','SQL','V1__init.sql',1713627069,'root','2026-12-23 07:45:26',36,1),
  (2,'2','user表新增newEmail字段','SQL','V2__user表新增newEmail字段.sql',-244911205,'root','2026-12-23 07:45:26',6,1),
  (3,'3','bookmark表删除唯一索引，修改name长度','SQL','V3__bookmark表删除唯一索引，修改name长度.sql',-589545405,'root','2026-12-23 07:45:26',6,1),
  (4,'4','新增免验证url','SQL','V4__新增免验证url.sql',-948007055,'root','2026-12-23 07:45:26',2,1),
  (5,'5','增加索引','SQL','V5__增加索引.sql',1584064845,'root','2026-12-23 07:45:26',5,1),
  (6,'6','用户表记录上次修改书签时间','SQL','V6__用户表记录上次修改书签时间.sql',-661196736,'root','2026-12-23 07:45:26',6,1),
  (7,'7','增加反馈表','SQL','V7__增加反馈表.sql',-508287230,'root','2026-12-23 07:45:26',4,1),
  (8,'8','增加url','SQL','V8__增加url.sql',321651508,'root','2026-12-23 07:45:26',2,1),
  (9,'9','bookmark增加拼音','SQL','V9__bookmark增加拼音.sql',772927421,'root','2026-12-23 07:45:26',6,1),
  (10,'10','用户表用版本代替修改时间','SQL','V10__用户表用版本代替修改时间.sql',769966982,'root','2026-12-23 07:45:26',9,1),
  (11,'11','bookmark表增加字段记录访问次数','SQL','V11__bookmark表增加字段记录访问次数.sql',45177882,'root','2026-12-23 07:45:26',5,1),
  (12,'12','bookmark增加userId,bookmarkId索引','SQL','V12__bookmark增加userId,bookmarkId索引.sql',1126459995,'root','2026-12-23 07:45:26',5,1),
  (13,'13','user表增加索引','SQL','V13__user表增加索引.sql',1180817436,'root','2026-12-23 07:45:26',6,1),
  (14,'14','增加字段记录登录失败次数','SQL','V14__增加字段记录登录失败次数.sql',1345286895,'root','2026-12-23 07:45:26',4,1),
  (15,'15','新增免验证url','SQL','V15__新增免验证url.sql',1077528746,'root','2026-12-23 07:45:26',1,1),
  (16,'16','user表改结构','SQL','V16__user表改结构.sql',61526274,'root','2026-12-23 07:45:26',14,1),
  (17,'17','user表增加默认搜索引擎','SQL','V17__user表增加默认搜索引擎.sql',-1785883778,'root','2026-12-23 07:45:26',6,1),
  (18,'18','新增免验证url','SQL','V18__新增免验证url.sql',532304732,'root','2026-12-23 07:45:26',2,1),
  (19,'19','新增公告表','SQL','V19__新增公告表.sql',-1390070413,'root','2026-12-23 07:45:26',17,1),
  (20,'20','新增书签固定表','SQL','V20__新增书签固定表.sql',1776572199,'root','2026-12-23 07:45:26',10,1),
  (21,'21','新增域名path表','SQL','V21__新增域名path表.sql',-1142611331,'root','2026-12-23 07:45:26',8,1),
  (22,'22','新增全局配置表','SQL','V22__新增全局配置表.sql',-556696314,'root','2026-12-23 07:45:26',5,1),
  (23,'23','插件版本更新','SQL','V23__插件版本更新.sql',-14156690,'root','2026-12-23 07:45:26',1,1),
  (24,'24','增加搜索引擎表','SQL','V24__增加搜索引擎表.sql',1602793303,'root','2026-12-23 07:45:26',8,1),
  (25,'25','bookmarkname长度加长','SQL','V25__bookmarkname长度加长.sql',-1050858726,'root','2026-12-23 07:45:26',4,1),
  (26,'26','增加用户上次使用时间','SQL','V26__增加用户上次使用时间.sql',-181454782,'root','2026-12-23 07:45:26',6,1),
  (27,'27','新增角色权限体系','SQL','V27__新增角色权限体系.sql',-689877582,'root','2026-12-23 07:45:26',12,1),
  (28,'28','用户表增加状态字段','SQL','V28__用户表增加状态字段.sql',-1743600852,'root','2026-12-23 07:45:26',8,1),
  (29,'29','改为管理员身份鉴权','SQL','V29__改为管理员身份鉴权.sql',335745518,'root','2026-12-23 07:45:26',13,1),
  (30,'30','账号个人数据级联删除','SQL','V30__账号个人数据级联删除.sql',916063169,'root','2026-12-23 07:45:26',67,1),
  (31,'31','插件版本更新','SQL','V31__插件版本更新.sql',-1572267542,'root','2026-12-23 07:45:26',2,1),
  (32,'32','新增Chrome书签同步目录对','SQL','V32__新增Chrome书签同步目录对.sql',1121252023,'root','2026-12-23 07:45:26',12,1),
  (33,'33','记录Chrome书签同步已接受操作','SQL','V33__记录Chrome书签同步已接受操作.sql',1349038967,'root','2026-12-23 07:45:26',8,1);

CREATE TABLE `user` (
  `userId` int unsigned NOT NULL AUTO_INCREMENT,
  `githubId` bigint NOT NULL DEFAULT '-1',
  `username` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `email` varchar(40) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `newEmail` varchar(255) NOT NULL DEFAULT '',
  `icon` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `password` char(40) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `createTime` bigint NOT NULL DEFAULT '0',
  `lastLoginTime` bigint NOT NULL DEFAULT '0',
  `version` int unsigned NOT NULL DEFAULT '0',
  `status` tinyint NOT NULL DEFAULT '1',
  `isAdmin` tinyint NOT NULL DEFAULT '0',
  `defaultSearchEngine` enum('baidu','google','bing') NOT NULL DEFAULT 'baidu',
  `lastSyncAnnounceDate` bigint NOT NULL DEFAULT '0',
  `lastActiveTime` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`userId`) USING BTREE,
  UNIQUE KEY `userNameIndex` (`username`) USING BTREE,
  UNIQUE KEY `emailIndex` (`email`) USING BTREE,
  KEY `githubIdIndex` (`githubId`),
  KEY `new_email_index` (`newEmail`),
  KEY `adminStatusIndex` (`isAdmin`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `user` (`userId`, `githubId`, `username`, `email`, `newEmail`, `icon`, `password`, `createTime`, `lastLoginTime`, `version`, `status`, `isAdmin`, `defaultSearchEngine`, `lastSyncAnnounceDate`, `lastActiveTime`) VALUES
  (1,-1,'admin','admin@example.com','','/favicon.ico','10470c3b4b1fed12c3baac014be15fac67c6e815',1798011927958,1798011929662,0,1,1,'baidu',0,'2026-12-23 07:45:27'),
  (2,-1,'T29af3a16','T29af3a16@test.invalid','','/favicon.ico','3d76f26cb32c81acc7893c90811f58b7f67b6510',1798011928180,1798011929594,20,1,0,'baidu',0,'2026-12-23 07:45:28'),
  (3,-1,'O44a85f9a','O44a85f9a@test.invalid','','/favicon.ico','3d76f26cb32c81acc7893c90811f58b7f67b6510',1798011928216,1798011928216,0,1,0,'baidu',0,'2026-12-23 07:45:28');

CREATE TABLE `search_engine` (
  `id` int NOT NULL AUTO_INCREMENT,
  `userId` int unsigned NOT NULL,
  `checked` tinyint NOT NULL DEFAULT '0',
  `name` varchar(20) DEFAULT NULL,
  `url` varchar(500) DEFAULT NULL,
  `icon` varchar(20) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `search_engine_userId_index` (`userId`),
  CONSTRAINT `fk_search_engine_userId` FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `search_engine` (`id`, `userId`, `checked`, `name`, `url`, `icon`) VALUES
  (1001,1,1,'百度','https://www.baidu.com/s?ie=UTF-8&wd=%s','icon-baidu'),
  (1002,1,0,'必应','https://www.bing.com/search?q=%s','icon-bing'),
  (1003,1,0,'谷歌','https://www.google.com/search?q=%s','icon-google'),
  (1004,2,1,'百度','https://www.baidu.com/s?ie=UTF-8&wd=%s','icon-baidu'),
  (1005,2,0,'必应','https://www.bing.com/search?q=%s','icon-bing'),
  (1006,2,0,'谷歌','https://www.google.com/search?q=%s','icon-google'),
  (1007,3,1,'百度','https://www.baidu.com/s?ie=UTF-8&wd=%s','icon-baidu'),
  (1008,3,0,'必应','https://www.bing.com/search?q=%s','icon-bing'),
  (1009,3,0,'谷歌','https://www.google.com/search?q=%s','icon-google');

CREATE TABLE `global_config` (
  `code` varchar(20) NOT NULL,
  `value` varchar(100) NOT NULL,
  `description` varchar(100) NOT NULL,
  PRIMARY KEY (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `global_config` (`code`, `value`, `description`) VALUES
  ('pluginVersion','1.1','浏览器插件版本');

CREATE TABLE `feedback` (
  `feedbackId` int unsigned NOT NULL AUTO_INCREMENT,
  `userId` int unsigned DEFAULT NULL,
  `type` enum('bug','advice') NOT NULL,
  `content` varchar(1000) NOT NULL,
  PRIMARY KEY (`feedbackId`),
  KEY `feedback_userId_index` (`userId`),
  CONSTRAINT `fk_feedback_userId` FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `notify_announce` (
  `notifyAnnounceId` int NOT NULL AUTO_INCREMENT,
  `senderId` int NOT NULL,
  `title` varchar(200) NOT NULL,
  `content` text,
  `createdDate` bigint NOT NULL,
  `startDate` bigint NOT NULL,
  `endDate` bigint NOT NULL,
  PRIMARY KEY (`notifyAnnounceId`),
  KEY `notify_announce_created_date_index` (`createdDate`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `user_notify_announce` (
  `userId` int unsigned NOT NULL,
  `notifyAnnounceId` int NOT NULL,
  `status` tinyint DEFAULT '0',
  `readDate` bigint DEFAULT NULL,
  PRIMARY KEY (`userId`,`notifyAnnounceId`),
  KEY `user_notify_announce_user_status_index` (`userId`,`status`),
  CONSTRAINT `fk_user_notify_announce_userId` FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `bookmark` (
  `bookmarkId` int unsigned NOT NULL AUTO_INCREMENT,
  `userId` int unsigned NOT NULL,
  `path` varchar(500) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `type` tinyint NOT NULL,
  `name` varchar(2000) NOT NULL,
  `searchKey` text NOT NULL,
  `url` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `icon` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `sort` int unsigned NOT NULL,
  `addTime` bigint NOT NULL,
  `createTime` bigint unsigned NOT NULL,
  `visitNum` int unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`bookmarkId`) USING BTREE,
  KEY `userId_path_index` (`userId`,`path`) USING BTREE,
  KEY `userId_bookmarkId_index` (`userId`,`bookmarkId`) USING BTREE,
  CONSTRAINT `fk_bookmark_userId` FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `bookmark` (`bookmarkId`, `userId`, `path`, `type`, `name`, `searchKey`, `url`, `icon`, `sort`, `addTime`, `createTime`, `visitNum`) VALUES
  (1,2,'',1,'部分同步','部分同步||bufentongbu||bftb','','',1,1798011928273,1798011928273,0),
  (2,2,'',1,'外部','外部||waibu||wb','','',2,1798011928461,1798011928461,0),
  (4,2,'.1',0,'重复','重复||chongfu||cf||https://EXAMPLE.invalid','https://EXAMPLE.invalid','',1,1798011928520,1798011928520,0),
  (5,2,'.1',0,'重复','重复||chongfu||cf||https://example.invalid/','https://example.invalid/','',2,1798011928535,1798011928535,0),
  (9,2,'.1',0,'新内容','新内容||xinneirong||xnr||https://example.invalid/','https://example.invalid/','',3,1798011928923,1798011928923,0),
  (11,2,'.2',1,'复制','复制||fuzhi||fz','','',1,1798011929263,1798011929263,0),
  (12,2,'.2',0,'原始标题','原始标题||yuanshibiaoti||ysbt||https://example.invalid/','https://example.invalid/','',2,1798011929270,1798011929270,0),
  (13,2,'',1,'增量','增量||zengliang||zl','','',3,1798011929325,1798011929325,0),
  (16,2,'.13.18',0,'移动后保留','移动后保留||yidonghoubaoliu||ydhbl||https://example.invalid/','https://example.invalid/','',1,1798011929344,1798011929344,0),
  (18,2,'.13',1,'新目录','新目录||xinmulu||xml','','',1,1798011929534,1798011929534,0),
  (19,2,'.13.18',0,'新增链接','新增链接||xinzenglianjie||xzlj||https://new.invalid/','https://new.invalid/','',2,1798011929537,1798011929537,0),
  (20,2,'.13',1,'后续网页更改','后续网页更改||houxuwangyegenggai||hxwygg','','',2,1798011929572,1798011929572,0);

CREATE TABLE `pin_bookmark` (
  `id` int NOT NULL AUTO_INCREMENT,
  `userId` int unsigned NOT NULL,
  `bookmarkId` int NOT NULL,
  `sort` mediumint unsigned NOT NULL,
  `createDate` bigint DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `pin_bookmark_bookmarkId_IDX` (`bookmarkId`) USING BTREE,
  KEY `pin_bookmark_userId_IDX` (`userId`) USING BTREE,
  CONSTRAINT `fk_pin_bookmark_userId` FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `pin_bookmark` (`id`, `userId`, `bookmarkId`, `sort`, `createDate`) VALUES
  (1,2,4,1,1798011928780),
  (2,2,7,2,1798011928790);

CREATE TABLE `bookmark_sync_pair` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `pairId` varchar(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `userId` int unsigned NOT NULL,
  `profileUuid` varchar(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `chromeRootId` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `appRootBookmarkId` int unsigned NOT NULL,
  `lastOperationId` varchar(36) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `lastOperationAcceptedAt` bigint DEFAULT NULL,
  `lastOperationResult` longtext,
  `createTime` bigint NOT NULL,
  `updateTime` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `bookmark_sync_pair_pairId_unique` (`pairId`),
  UNIQUE KEY `bookmark_sync_pair_profile_chrome_unique` (`userId`,`profileUuid`,`chromeRootId`),
  UNIQUE KEY `bookmark_sync_pair_profile_app_unique` (`userId`,`profileUuid`,`appRootBookmarkId`),
  CONSTRAINT `fk_bookmark_sync_pair_userId` FOREIGN KEY (`userId`) REFERENCES `user` (`userId`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `bookmark_sync_pair` (`id`, `pairId`, `userId`, `profileUuid`, `chromeRootId`, `appRootBookmarkId`, `lastOperationId`, `lastOperationAcceptedAt`, `lastOperationResult`, `createTime`, `updateTime`) VALUES
  (2,'1a214f1d-7f42-41bb-92a4-385c0ec44377',2,'54b49313-e29e-4e0c-87ca-969ed94a73d8','1',1,NULL,NULL,NULL,1798011928648,1798011928648),
  (5,'303a79ad-38ef-42de-a5e9-961ae7415a97',2,'671560bc-9e35-4441-94c0-ac1ac9e041fc','1',1,NULL,NULL,NULL,1798011929201,1798011929201),
  (6,'f15f2697-4dc7-41a3-81ee-831169c2977c',2,'e69700c1-9b0f-45a4-8bb7-961c4d2d9e63','1',1,'51de99b6-9462-4fa6-ab83-deef95e38358',1798011929244,'{\"confirmationId\":\"51de99b6-9462-4fa6-ab83-deef95e38358\",\"finalizeOperationId\":null,\"pairId\":\"f15f2697-4dc7-41a3-81ee-831169c2977c\",\"direction\":\"KEEP_BROWSER\",\"fingerprint\":\"e8f754d81176e6da05d42308cf2bcfc3286d7a0d2009baead740081786445fd3\",\"chromeTreeHash\":\"b949d2c376e7e995ba4f281a1772de837355c1e38acbf9c9223a97bbd00ac7c1\",\"revision\":\"4f527a162e01c2d32f5d0b91781675ccf38bce5202accc533021cad5809f02e2\",\"deletedCount\":1,\"affectedProfiles\":[{\"profileUuid\":\"54b49313-e29e-4e0c-87ca-969ed94a73d8\",\"pairId\":\"1a214f1d-7f42-41bb-92a4-385c0ec44377\",\"appRootBookmarkId\":1},{\"profileUuid\":\"671560bc-9e35-4441-94c0-ac1ac9e041fc\",\"pairId\":\"303a79ad-38ef-42de-a5e9-961ae7415a97\",\"appRootBookmarkId\":1}],\"tree\":[{\"appId\":4,\"chromeId\":\"4\",\"title\":\"重复\",\"url\":\"https://EXAMPLE.invalid\",\"children\":null},{\"appId\":5,\"chromeId\":\"5\",\"title\":\"重复\",\"url\":\"https://example.invalid/\",\"children\":null},{\"appId\":9,\"chromeId\":\"6\",\"title\":\"新内容\",\"url\":\"https://example.invalid/\",\"children\":null}],\"acceptedAt\":\"1798011929244\"}',1798011929241,1798011929244),
  (7,'566ee3ec-c781-4189-b9e1-294ad36cc668',2,'c19d58ff-875b-4990-b7be-77edc69fce4b','1',11,NULL,NULL,NULL,1798011929281,1798011929281),
  (8,'11dc4f33-52db-4b35-8cba-d171c4aa22a0',2,'244e4a2f-4ec7-48ca-be8f-5cc57d29cae5','1',13,'6f4472e0-5edb-40a0-aaae-1dfd89f752d3',1798011929542,'{\"operationId\":\"6f4472e0-5edb-40a0-aaae-1dfd89f752d3\",\"revision\":\"aa7d5991a172153e0f5119386d43d3397edbf25e094604c2cccc33f5080a9a10\",\"tree\":[{\"appId\":18,\"chromeId\":\"E\",\"title\":\"新目录\",\"url\":null,\"children\":[{\"appId\":16,\"chromeId\":\"B\",\"title\":\"移动后保留\",\"url\":\"https://example.invalid/\",\"children\":null},{\"appId\":19,\"chromeId\":\"F\",\"title\":\"新增链接\",\"url\":\"https://new.invalid/\",\"children\":null}]}],\"acceptedAt\":\"1798011929542\"}',1798011929341,1798011929542),
  (9,'f9c91f6e-6676-4cfd-841b-36b3cfb7177d',2,'0d5f2902-d545-4795-9da5-989b3bc730d4','1',15,NULL,NULL,NULL,1798011929476,1798011929476);

CREATE TABLE `bookmark_sync_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `pairId` varchar(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `appBookmarkId` int unsigned NOT NULL,
  `chromeId` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL,
  `createTime` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `bookmark_sync_item_pair_app_unique` (`pairId`,`appBookmarkId`),
  UNIQUE KEY `bookmark_sync_item_pair_chrome_unique` (`pairId`,`chromeId`),
  CONSTRAINT `fk_bookmark_sync_item_pairId` FOREIGN KEY (`pairId`) REFERENCES `bookmark_sync_pair` (`pairId`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO `bookmark_sync_item` (`id`, `pairId`, `appBookmarkId`, `chromeId`, `createTime`) VALUES
  (1,'1a214f1d-7f42-41bb-92a4-385c0ec44377',3,'2',1798011928652),
  (2,'1a214f1d-7f42-41bb-92a4-385c0ec44377',4,'4',1798011928653),
  (3,'1a214f1d-7f42-41bb-92a4-385c0ec44377',5,'5',1798011928654),
  (4,'1a214f1d-7f42-41bb-92a4-385c0ec44377',6,'6',1798011928657),
  (5,'1a214f1d-7f42-41bb-92a4-385c0ec44377',7,'3',1798011928659),
  (14,'f15f2697-4dc7-41a3-81ee-831169c2977c',4,'4',1798011929242),
  (15,'f15f2697-4dc7-41a3-81ee-831169c2977c',5,'5',1798011929243),
  (16,'f15f2697-4dc7-41a3-81ee-831169c2977c',9,'6',1798011929243),
  (17,'566ee3ec-c781-4189-b9e1-294ad36cc668',12,'99',1798011929283),
  (19,'11dc4f33-52db-4b35-8cba-d171c4aa22a0',16,'B',1798011929345),
  (22,'f9c91f6e-6676-4cfd-841b-36b3cfb7177d',16,'x',1798011929478),
  (23,'f9c91f6e-6676-4cfd-841b-36b3cfb7177d',17,'y',1798011929479),
  (24,'11dc4f33-52db-4b35-8cba-d171c4aa22a0',18,'E',1798011929535),
  (25,'11dc4f33-52db-4b35-8cba-d171c4aa22a0',19,'F',1798011929538);
