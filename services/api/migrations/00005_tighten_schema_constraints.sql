-- +goose Up
ALTER TABLE workouts RENAME CONSTRAINT original_name TO workouts_original_fields_pair_check;
ALTER TABLE workouts ADD CONSTRAINT workouts_name_nonblank_check CHECK (length(btrim(name)) > 0);
ALTER TABLE change_log ADD CONSTRAINT change_log_entity_type_check CHECK (entity_type IN ('workout', 'workout_set'));

-- +goose Down
ALTER TABLE change_log DROP CONSTRAINT change_log_entity_type_check;
ALTER TABLE workouts DROP CONSTRAINT workouts_name_nonblank_check;
ALTER TABLE workouts RENAME CONSTRAINT workouts_original_fields_pair_check TO original_name;
