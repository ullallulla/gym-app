# Learning checkpoint

Updated: 2026-12-18.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, Go `package main` split, React `App.tsx` split, Milestone 2 schema design (`PLAN.md`), `processed_operations` helpers (`operations.go`), exercise library endpoints + DB tests (`exercises.go`, `db_test.go`), and `GET /api/workouts/{id}/exercises` (`workout_exercises.go`, `main.go`).

## Active exercise — `workout_exercises` endpoints (`services/api/cmd/server/workout_exercises.go`)

- **Next:** Add `POST /api/workouts/{id}/exercises` (`createWorkoutExercise`) in `workout_exercises.go` and wire it in `main.go`: accept optional `id` and exactly one of `preset_exercise_id` or `custom_exercise_id`; handle `processed_operations` retry (`200` on match, `409` on mismatch/other-user ID); lock parent workout `FOR UPDATE` (`404` if missing), verify preset or active owned custom exercise (`404` if missing), append position `COALESCE(MAX(position), 0) + 1`, increment `workouts.revision`, record `processed_operations` + `change_log` (`workout_exercise`/`create`), and return `201`.
- Remaining in this block: `PUT /api/workouts/{id}/exercises/order` (atomic reorder + `reorder` change-log event) and DB tests.
- Note: `TestUpdateWorkoutSetConflictDB` expects the pre-migration-7 `workout_sets` schema until the queued `workout_sets` update; run other DB tests with `-run`.

## Queued next steps

1. Update `workout_sets` API (and `TestUpdateWorkoutSetConflictDB`) for blocks, positions, nullable kg/reps, `completed_at`, and block revision bumps.
2. Update web UI for exercise chooser, blocks, completion checkmarks, prefilling, and reordering.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-18, `listWorkoutExercises` (`workout_exercises.go`, `main.go`) passed.
- Actual checks: 2026-12-18, `gofmt -l services/api/cmd/server`, `go -C services/api vet ./...`, and `go -C services/api test -count=1 ./...` (unit tests) pass.
- User results: 2026-12-17, `TestListExercisesDB`, `TestCreateCustomExerciseDB`, and `TestUpdateCustomExerciseDB` passed against `gym_app_test`.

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
