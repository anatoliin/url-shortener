DROP INDEX IF EXISTS urls_active_user_id_idx;

ALTER TABLE urls
    DROP COLUMN IF EXISTS is_deleted;
