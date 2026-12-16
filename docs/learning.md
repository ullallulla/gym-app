# Learning checkpoint

Updated: 2026-12-16.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, DB tests in `services/api/cmd/server/db_test.go`, Go `package main` split, React `App.tsx` split, and Milestone 2 schema design (`PLAN.md`).

## Active exercise — Go exercise library API (`services/api/cmd/server/exercises.go`)

Not started. Build `services/api/cmd/server/exercises.go` (wired in `main.go`) in small steps:
- **Start here — `GET /api/exercises`**: return `{ presets, custom }` (`PresetExercise` + active `CustomExercise` rows where `archived_at IS NULL`), ordered by `lower(btrim(name)), id`.
- **`POST /api/custom-exercises`**: create with optional client UUID `id`, reusable `processed_operations` retry helper (`request_hash`), active-name conflict (409), and `change_log` event (`entity_type = 'custom_exercise'`).
- **`PUT /api/custom-exercises/{id}`**: rename an active custom exercise with `expected_revision` (409 on stale revision or duplicate active name) + `update` change-log event.
- Add unit + DB tests in `db_test.go` (add `workout_exercises`, `custom_exercises`, `processed_operations` to `openTestPool` `TRUNCATE`).

## Queued next steps

1. Add `workout_exercises` endpoints (list/create/reorder blocks) and update `workout_sets` API for blocks, positions, nullable kg/reps, and `completed_at`.
2. Update web UI for exercise chooser, blocks, completion checkmarks, prefilling, and reordering.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-16, `00007_add_workout_exercises.sql`.
- Actual checks: 2026-12-16, `gofmt -l`, `go -C services/api vet ./...`, Go unit tests, `vp check` pass (pre-migration 7).
- User results: 2026-12-16, migration 7 `up`/`down`/`up` and 4-set legacy backfill verification on `gym_app_test` passed.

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
