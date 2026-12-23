CREATE TABLE bookmark_sync_pair (
    pair_id varchar(36) PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    profile_uuid varchar(36) NOT NULL,
    chrome_root_id varchar(255) NOT NULL,
    app_root_bookmark_id bigint NOT NULL,
    create_time bigint NOT NULL,
    update_time bigint NOT NULL,
    last_operation_id varchar(36),
    last_operation_accepted_at bigint,
    last_operation_result jsonb,
    UNIQUE (user_id, pair_id),
    UNIQUE (user_id, profile_uuid, chrome_root_id),
    UNIQUE (user_id, profile_uuid, app_root_bookmark_id),
    FOREIGN KEY (user_id, app_root_bookmark_id) REFERENCES bookmark(user_id, bookmark_id) ON DELETE CASCADE
);
CREATE INDEX sync_roots ON bookmark_sync_pair(user_id, app_root_bookmark_id);

CREATE TABLE bookmark_sync_item (
    user_id bigint NOT NULL,
    pair_id varchar(36) NOT NULL,
    app_bookmark_id bigint NOT NULL,
    chrome_id varchar(255) NOT NULL,
    create_time bigint NOT NULL,
    PRIMARY KEY (pair_id, app_bookmark_id),
    UNIQUE (pair_id, chrome_id),
    FOREIGN KEY (user_id, pair_id) REFERENCES bookmark_sync_pair(user_id, pair_id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, app_bookmark_id) REFERENCES bookmark(user_id, bookmark_id) ON DELETE CASCADE
);
CREATE INDEX sync_items ON bookmark_sync_item(user_id, app_bookmark_id);
