# Learning checkpoint

Updated: 2026-12-16.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–6 (`00006_add_exercises_and_processed_operations.sql`), `ownership_fixture.sql`, DB tests in `services/api/cmd/server/db_test.go`, Go `package main` split, React `App.tsx` split, and Milestone 2 schema design (`PLAN.md`).

## Active exercise — Write migration 7 (`00007_add_workout_exercises.sql`)

Not started. Create `services/api/migrations/00007_add_workout_exercises.sql` (`-- +goose Up` / `-- +goose Down`):
- Create `workout_exercises` (`id`, `user_id`, `workout_id`, nullable `preset_exercise_id`/`custom_exercise_id` with exactly-one check, `position > 0`, `revision > 0`, `created_at`), `UNIQUE (user_id, id)`, owner-scoped FKs to `workouts` and `custom_exercises`, FK to `preset_exercises`, and index `(user_id, workout_id, position, id)`.
- Alter `workout_sets`: add `workout_exercise_id`, `position > 0`, `completed_at`; make `reps`/`weight_kg` nullable with `completed_at IS NULL OR (reps IS NOT NULL AND weight_kg IS NOT NULL)`.
- Migrate legacy `workout_sets`: one `custom_exercises` row per `(user_id, lower(btrim(exercise_name)))` (earliest spelling), one `workout_exercises` block per contiguous exact-name run ordered by `(created_at, id)`, and backfill `workout_exercise_id`, per-block `position`, `completed_at = created_at`.
- Set `NOT NULL` + owner-scoped FK `(user_id, workout_exercise_id)`, add `(user_id, workout_exercise_id, position, id)` index, drop legacy `workout_id` and `exercise_name`.
- Verify `goose up`/`down`/`up` + legacy backfill on `gym_app_test`.

## Queued next steps

1. Update Go API + DB tests for exercises, blocks, sets, and block reordering.
2. Update web UI for exercise chooser, blocks, completion checkmarks, prefilling, and reordering.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-16, `00006_add_exercises_and_processed_operations.sql`.
- Actual checks: 2026-12-16, `gofmt -l`, `go -C services/api vet ./...`, Go unit tests, `vp check` pass.
- User results: 2026-12-16, migration 6 `up`/`down`/`up` and `go -C services/api test -v -count=1 ./...` on `gym_app_test` passed.

## Startup

From root, separate terminals; user shell: Fish.

```fish
sudo docker compose up --wait db
set -gx DATABASE_URL 'postgres://gym_app:gym_app_dev@127.0.0.1:5432/gym_app?sslmode=disable'
goose -dir services/api/migrations postgres "$DATABASE_URL" up
go -C services/api run ./cmd/server
```

Test DB: `set -gx TEST_DATABASE_URL 'postgres://gym_app:gym_app_dev@127.0.0.1:5432/gym_app_test?sslmode=disable'`, then `go -C services/api test -v -count=1 ./...`.
Web: `apps/web`, `vp run dev`. WSL: `vp run dev --host <WSL-IP> --port 5173 --strictPort` (IP: `hostname -I`). Restart Go API after Go changes.
