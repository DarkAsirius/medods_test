ALTER TABLE tasks
    ADD COLUMN scheduled_at        TIMESTAMPTZ,
    ADD COLUMN recurrence_type     TEXT,
    ADD COLUMN recurrence_settings JSONB,
    ADD COLUMN recurrence_group_id TEXT;

CREATE INDEX IF NOT EXISTS idx_tasks_recurrence_group_id ON tasks (recurrence_group_id);
