-- +goose Up
CREATE TABLE processed_operations (
    user_id TEXT NOT NULL,
    operation_id UUID NOT NULL,
    request_hash TEXT NOT NULL CHECK (length(btrim(request_hash)) > 0),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('workout', 'workout_set', 'custom_exercise', 'workout_exercise')),
    entity_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(user_id, operation_id)
);

CREATE TABLE preset_exercises (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0)
);

CREATE UNIQUE INDEX preset_exercises_name_unique_idx
    ON preset_exercises (lower(btrim(name)));

INSERT INTO preset_exercises (id, name) VALUES
    ('9ab893ec-9955-40bb-aa83-e8bfb587b53f', 'Bench Press'),
    ('293a9d70-04b1-4e97-9524-660ac9480990', 'Barbell Squat'),
    ('01de769b-c32a-4e31-8a49-3d66d1fd53fc', 'Deadlift');

CREATE TABLE custom_exercises (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id TEXT NOT NULL,
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ,
    CONSTRAINT custom_exercises_user_id_id_key UNIQUE (user_id, id)
);

CREATE UNIQUE INDEX custom_exercises_active_name_unique_idx
    ON custom_exercises (user_id, lower(btrim(name)))
    WHERE archived_at IS NULL;

ALTER TABLE change_log
    DROP CONSTRAINT change_log_entity_type_check,
    ADD CONSTRAINT change_log_entity_type_check
        CHECK (entity_type IN ('workout', 'workout_set', 'custom_exercise', 'workout_exercise'));

ALTER TABLE change_log
    DROP CONSTRAINT change_log_operation_check,
    ADD CONSTRAINT change_log_operation_check
        CHECK (operation IN ('create', 'update', 'delete', 'reorder'));

-- +goose Down
ALTER TABLE change_log
    DROP CONSTRAINT change_log_operation_check,
    ADD CONSTRAINT change_log_operation_check
        CHECK (operation IN ('create', 'update', 'delete'));
ALTER TABLE change_log
    DROP CONSTRAINT change_log_entity_type_check,
    ADD CONSTRAINT change_log_entity_type_check
        CHECK (entity_type IN ('workout', 'workout_set'));
DROP TABLE custom_exercises;
DROP TABLE preset_exercises;
DROP TABLE processed_operations;
