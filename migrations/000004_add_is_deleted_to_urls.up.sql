ALTER TABLE urls
    ADD COLUMN is_deleted BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX urls_active_user_id_idx
    ON urls (user_id)
    WHERE is_deleted = FALSE;
