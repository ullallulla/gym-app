-- +goose Up
CREATE TABLE workout_exercises(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id TEXT NOT NULL,
    workout_id UUID NOT NULL,
    preset_exercise_id UUID,
    custom_exercise_id UUID,
    position INTEGER NOT NULL CHECK (position > 0),
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT workout_exercises_exercise_ref_check
        CHECK (num_nonnulls(preset_exercise_id, custom_exercise_id) = 1),
    CONSTRAINT workout_exercises_user_id_id_key
        UNIQUE (user_id, id),
    CONSTRAINT workout_exercises_workout_owner_fk
        FOREIGN KEY (user_id, workout_id)
        REFERENCES workouts (user_id, id),
    CONSTRAINT workout_exercises_custom_exercise_owner_fk
        FOREIGN KEY (user_id, custom_exercise_id)
        REFERENCES custom_exercises (user_id, id),
    CONSTRAINT workout_exercises_preset_exercise_fk
        FOREIGN KEY (preset_exercise_id)
        REFERENCES preset_exercises (id)
);

CREATE INDEX workout_exercises_workout_order_idx
    ON workout_exercises (user_id, workout_id, position, id);


ALTER TABLE workout_sets
    ADD COLUMN workout_exercise_id UUID,
    ADD COLUMN position INTEGER CHECK (position > 0),
    ADD COLUMN completed_at TIMESTAMPTZ,
    ALTER COLUMN reps DROP NOT NULL,
    ALTER COLUMN weight_kg DROP NOT NULL,
    ADD CONSTRAINT workout_sets_completion_fields_check CHECK (completed_at IS NULL OR (reps IS NOT
    NULL AND weight_kg IS NOT NULL));

INSERT INTO custom_exercises (user_id, name, created_at)
SELECT DISTINCT ON (user_id, lower(btrim(exercise_name)))
    user_id,
    btrim(exercise_name),
    created_at
FROM workout_sets
ORDER BY user_id, lower(btrim(exercise_name)), created_at, id
ON CONFLICT (user_id, lower(btrim(name))) WHERE archived_at IS NULL DO NOTHING;

WITH ordered_sets AS (
    SELECT id, user_id, workout_id, exercise_name, created_at,
        LAG(exercise_name) OVER (
            PARTITION BY user_id, workout_id
            ORDER BY created_at, id
        ) AS prev_exercise_name
    FROM workout_sets
),
grouped_sets AS (
    SELECT id, user_id, workout_id, exercise_name, created_at,
        SUM(
            CASE
                WHEN prev_exercise_name IS DISTINCT FROM exercise_name THEN 1
                ELSE 0
            END
        ) OVER (
            PARTITION BY user_id, workout_id
            ORDER BY created_at, id
        )::INTEGER AS block_position
    FROM ordered_sets
),
positioned_sets AS (
    SELECT id, user_id, workout_id, exercise_name, created_at, block_position,
        ROW_NUMBER() OVER (
            PARTITION BY user_id, workout_id, block_position
            ORDER BY created_at, id
        )::INTEGER AS set_position
    FROM grouped_sets
),
inserted_blocks AS (
    INSERT INTO workout_exercises (user_id, workout_id, custom_exercise_id, position,created_at)
    SELECT ps.user_id, ps.workout_id, ce.id, ps.block_position, MIN(ps.created_at)
    FROM positioned_sets ps
    JOIN custom_exercises ce
        ON ce.user_id = ps.user_id
        AND lower(btrim(ce.name)) = lower(btrim(ps.exercise_name))
        AND ce.archived_at IS NULL
    GROUP BY ps.user_id, ps.workout_id, ps.block_position, ce.id
    RETURNING id, user_id, workout_id, position
)
UPDATE workout_sets ws
SET
    workout_exercise_id = ib.id,
    position = ps.set_position,
    completed_at = ws.created_at
FROM positioned_sets ps
JOIN inserted_blocks ib
    ON ib.user_id = ps.user_id
    AND ib.workout_id = ps.workout_id
    AND ib.position = ps.block_position
WHERE ws.id = ps.id;

DROP INDEX workout_sets_workout_order_idx;

ALTER TABLE workout_sets
    ALTER COLUMN workout_exercise_id SET NOT NULL,
    ALTER COLUMN position SET NOT NULL,
    ADD CONSTRAINT workout_sets_workout_exercise_owner_fk
        FOREIGN KEY (user_id, workout_exercise_id)
        REFERENCES workout_exercises (user_id, id),
    DROP CONSTRAINT workout_sets_workout_owner_fk,
    DROP COLUMN workout_id,
    DROP COLUMN exercise_name;


CREATE INDEX workout_sets_workout_exercise_order_idx
    ON workout_sets (user_id, workout_exercise_id, position, id)
;

-- +goose Down
DROP INDEX workout_sets_workout_exercise_order_idx;

ALTER TABLE workout_sets
    ADD COLUMN workout_id UUID,
    ADD COLUMN exercise_name TEXT CHECK (length(btrim(exercise_name)) > 0);

UPDATE workout_sets ws
SET
    workout_id = we.workout_id,
    exercise_name = COALESCE(pe.name, ce.name)
FROM workout_exercises we
LEFT JOIN preset_exercises pe
    ON pe.id = we.preset_exercise_id
LEFT JOIN custom_exercises ce
    ON ce.user_id = we.user_id
    AND ce.id = we.custom_exercise_id
WHERE ws.user_id = we.user_id
    AND ws.workout_exercise_id = we.id;

ALTER TABLE workout_sets
    ALTER COLUMN workout_id SET NOT NULL,
    ALTER COLUMN exercise_name SET NOT NULL,
    ALTER COLUMN reps SET NOT NULL,
    ALTER COLUMN weight_kg SET NOT NULL,
    ADD CONSTRAINT workout_sets_workout_owner_fk
        FOREIGN KEY (user_id, workout_id)
        REFERENCES workouts (user_id, id),
    DROP CONSTRAINT workout_sets_workout_exercise_owner_fk,
    DROP CONSTRAINT workout_sets_completion_fields_check,
    DROP COLUMN workout_exercise_id,
    DROP COLUMN position,
    DROP COLUMN completed_at;

CREATE INDEX workout_sets_workout_order_idx
    ON workout_sets (user_id, workout_id, created_at, id);

DROP TABLE workout_exercises;
