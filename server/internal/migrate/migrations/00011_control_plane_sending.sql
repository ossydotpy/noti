-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS batch_id UUID;
ALTER TABLE notifications ALTER COLUMN batch_id SET DEFAULT gen_random_uuid();

DROP PROCEDURE IF EXISTS noti_backfill_notification_batches(INT);

-- +goose StatementBegin
CREATE PROCEDURE noti_backfill_notification_batches(batch_size INT)
LANGUAGE plpgsql AS $$
DECLARE
    changed INT;
BEGIN
    LOOP
        UPDATE notifications
        SET batch_id = COALESCE(broadcast_id, id)
        WHERE id IN (
            SELECT id FROM notifications WHERE batch_id IS NULL LIMIT batch_size
        );
        GET DIAGNOSTICS changed = ROW_COUNT;
        COMMIT;
        EXIT WHEN changed = 0;
    END LOOP;
END $$;
-- +goose StatementEnd

CALL noti_backfill_notification_batches(1000);

DROP PROCEDURE IF EXISTS noti_backfill_notification_batches(INT);

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'notifications_batch_id_not_null'
          AND conrelid = 'notifications'::regclass
    ) THEN
        ALTER TABLE notifications ADD CONSTRAINT notifications_batch_id_not_null CHECK (batch_id IS NOT NULL) NOT VALID;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE notifications VALIDATE CONSTRAINT notifications_batch_id_not_null;
ALTER TABLE notifications ALTER COLUMN batch_id SET NOT NULL;
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_batch_id_not_null;

ALTER TABLE notifications ADD COLUMN IF NOT EXISTS admin_key_id UUID REFERENCES admin_keys(id) ON DELETE SET NULL;
ALTER TABLE broadcasts ADD COLUMN IF NOT EXISTS admin_key_id UUID REFERENCES admin_keys(id) ON DELETE SET NULL;

ALTER TABLE admin_keys DROP CONSTRAINT IF EXISTS admin_keys_scope_check;
ALTER TABLE admin_keys ADD CONSTRAINT admin_keys_scope_check CHECK (scope IN ('read', 'send', 'full'));

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_notifications_project_timeline ON notifications (project_id, created_at DESC, id DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_notifications_project_batch ON notifications (project_id, batch_id);

-- +goose Down
DROP PROCEDURE IF EXISTS noti_backfill_notification_batches(INT);
DROP INDEX CONCURRENTLY IF EXISTS idx_notifications_project_batch;
DROP INDEX CONCURRENTLY IF EXISTS idx_notifications_project_timeline;

ALTER TABLE admin_keys DROP CONSTRAINT IF EXISTS admin_keys_scope_check;
UPDATE admin_keys SET scope = 'read' WHERE scope = 'send';
ALTER TABLE admin_keys ADD CONSTRAINT admin_keys_scope_check CHECK (scope IN ('read', 'full'));

ALTER TABLE broadcasts DROP COLUMN IF EXISTS admin_key_id;

ALTER TABLE notifications DROP COLUMN IF EXISTS admin_key_id;
ALTER TABLE notifications ALTER COLUMN batch_id DROP DEFAULT;
ALTER TABLE notifications ALTER COLUMN batch_id DROP NOT NULL;
ALTER TABLE notifications DROP COLUMN IF EXISTS batch_id;
