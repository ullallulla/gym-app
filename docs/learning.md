# Learning checkpoint

Updated: 2026-12-15.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 workout-create retries, Go cleanup, migration 5 (`00005_tighten_schema_constraints.sql`), `ownership_fixture.sql`, and all 3 DB tests in `services/api/cmd/server/db_test.go` (`TestCreateWorkoutIdempotentRetryDB`, `TestCreateWorkoutConflictAndOwnershipDB`, `TestUpdateWorkoutSetConflictDB`) are complete and verified against Postgres.
- Next before Milestone 2 exercise library and blocks: split `services/api/cmd/server/main.go` (within `package main`) and split `apps/web/src/App.tsx`. Contracts and decisions are in `PLAN.md`.

## Active exercise — Split `services/api/cmd/server/main.go` within `package main`

In progress. Split `services/api/cmd/server/main.go` by resource while keeping everything in `package main` (no behavior changes):
- `main.go`: `application`, `healthHandler`, and `main()` (DB pool, routes, server startup).
- `workouts.go`: `Workout`, `CreateWorkoutRequest`, timestamp normalization, and workout handlers (`listWorkouts`, `getWorkout`, `createWorkout`).
- `workout_sets.go`: `WorkoutSet`, set request structs + `validate()`, timestamp normalization, and set handlers (`listWorkoutSets`, `createWorkoutSet`, `updateWorkoutSet`).
- Verify with `go -C services/api vet ./...` and `go -C services/api test -v -count=1 ./...` (and with `TEST_DATABASE_URL` when Postgres is up).

## Queued fix exercises

1. Split `apps/web/src/App.tsx` into smaller React components/hooks, then start Milestone 2 exercise library and blocks.

## Essential constraints

- Ownership is server-selected (`local-dev` until authentication).
- Allocate the per-user counter before entity lookup/writes; counter, entity, and event share one transaction. Retries/conflicts roll back provisional allocation.
- Enforce expected revisions; preserve the current weight representation.
- Keep reviews brief; broader database checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-15, `TestUpdateWorkoutSetConflictDB` reviewed in `services/api/cmd/server/db_test.go`.
- Actual checks: 2026-12-14, `vp check` passes in `apps/web`. 2026-12-15, `go vet ./...` and unit tests pass in `services/api` (3 DB tests skip cleanly without `TEST_DATABASE_URL`).
- User results: 2026-12-15, migration 5 `up`/`down`/`up` on `gym_app_test` and `go test -v -count=1 ./...` with `TEST_DATABASE_URL` completed; earlier milestone 1 browser flows and WSL listing verified.

## Startup

From root, separate terminals; user shell: Fish.

```fish
sudo docker compose up --wait db
set -gx DATABASE_URL 'postgres://gym_app:gym_app_dev@127.0.0.1:5432/gym_app?sslmode=disable'
goose -dir services/api/migrations postgres "$DATABASE_URL" up
go -C services/api run ./cmd/server
```

Web: `apps/web`, `vp run dev`. WSL: `vp run dev --host <WSL-IP> --port 5173 --strictPort` (IP: `hostname -I`); Windows direct IP works, localhost forwarding fails. Restart the Go API after Go changes.
