# Learning checkpoint

Updated: 2026-12-19.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, Go `package main` split, React `App.tsx` split, Milestone 2 schema design (`PLAN.md`), `processed_operations` helpers (`operations.go`), exercise library endpoints + DB tests (`exercises.go`, `db_test.go`), and `GET`/`POST`/`PUT .../order` workout exercise endpoints (`workout_exercises.go`, `main.go`).

## Active exercise — `workout_exercises` DB tests (`services/api/cmd/server/db_test.go`)

- **Next:** Write DB tests in `db_test.go` for `workout_exercises` endpoints, starting with `TestCreateAndListWorkoutExercisesDB` (create preset + custom + repeated block, verify `workouts.revision` bump + `change_log` + `processed_operations` retry `200` + payload/ownership conflicts `409` + archived/other-user custom exercise `404` + custom rename propagation on `GET`), followed by `TestReorderWorkoutExercisesDB`.
- Note: `TestUpdateWorkoutSetConflictDB` expects the pre-migration-7 `workout_sets` schema until the queued `workout_sets` update; run other DB tests with `-run`.

## Queued next steps

1. Update `workout_sets` API (and `TestUpdateWorkoutSetConflictDB`) for blocks, positions, nullable kg/reps, `completed_at`, and block revision bumps.
2. Update web UI for exercise chooser, blocks, completion checkmarks, prefilling, and reordering.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Give concrete, plain-English instructions in small steps; keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-20, `reorderWorkoutExercises` (`workout_exercises.go`) reviewed end-to-end and looks good.
- Actual checks: 2026-12-20, `gofmt -l services/api/cmd/server`, `go -C services/api vet ./...`, and `go -C services/api test -count=1 ./...` all passed.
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
