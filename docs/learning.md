# Learning checkpoint

Updated: 2026-12-17.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, DB tests in `services/api/cmd/server/db_test.go`, Go `package main` split, React `App.tsx` split, Milestone 2 schema design (`PLAN.md`), `GET /api/exercises`, `processed_operations` helpers (`operations.go`), and `POST /api/custom-exercises` (`exercises.go`, `main.go`).

## Active exercise — Go exercise library API (`services/api/cmd/server/`)

Build the remaining exercise library endpoint and tests:
- **Start here — `PUT /api/custom-exercises/{id}`** (wired in `main.go`): rename an active custom exercise (`archived_at IS NULL`) with `expected_revision` (404 if missing/archived/wrong owner, 409 on stale revision or duplicate active name) + `update` change-log event.
- Add unit + DB tests in `db_test.go` (add `workout_exercises`, `custom_exercises`, `processed_operations` to `openTestPool` `TRUNCATE`).

## Queued next steps

1. Add `workout_exercises` endpoints (list/create/reorder blocks) and update `workout_sets` API for blocks, positions, nullable kg/reps, and `completed_at`.
2. Update web UI for exercise chooser, blocks, completion checkmarks, prefilling, and reordering.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-17, `POST /api/custom-exercises` (`exercises.go`).
- Actual checks: 2026-12-17, `gofmt -l`, `go -C services/api vet ./...`, and Go unit tests pass.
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
