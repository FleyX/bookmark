-- A pending flag on the row coalesces edits and is removed with the bookmark.
ALTER TABLE bookmark ADD COLUMN icon_pending boolean NOT NULL DEFAULT false;
CREATE INDEX bookmark_pending_icons ON bookmark(bookmark_id) WHERE icon_pending;

CREATE FUNCTION queue_site_icon() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.url IS DISTINCT FROM OLD.url AND NEW.icon = OLD.icon THEN
        NEW.icon := '';
    END IF;
    IF NEW.icon = '/static/img/default-website-icon.svg' THEN
        NEW.icon := '';
    END IF;
    IF TG_OP = 'INSERT' OR NEW.url IS DISTINCT FROM OLD.url OR NEW.type IS DISTINCT FROM OLD.type
        OR NEW.icon IS DISTINCT FROM OLD.icon THEN
        NEW.icon_pending := NEW.type = 0 AND NEW.icon = '' AND NEW.url ~* '^https?://';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER bookmark_icon_queue BEFORE INSERT OR UPDATE OF url, type, icon ON bookmark
    FOR EACH ROW EXECUTE FUNCTION queue_site_icon();

UPDATE bookmark SET icon_pending = true WHERE type = 0 AND icon = '' AND url ~* '^https?://';

-- Existing V5 clients may have cached an empty icon at the current version.
UPDATE users u SET version = version + 1 WHERE EXISTS (
    SELECT FROM bookmark b WHERE b.user_id = u.user_id AND b.type = 0 AND b.icon = ''
);
