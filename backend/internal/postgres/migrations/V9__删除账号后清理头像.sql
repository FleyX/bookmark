-- Filesystem operations cannot participate in the account transaction.
-- Retain only the owner ID until its generated avatar files are gone.
CREATE TABLE pending_avatar_cleanup (
    user_id bigint PRIMARY KEY
);
