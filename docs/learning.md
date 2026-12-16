# Learning checkpoint

Updated: 2026-12-16.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 workout-create retries, migration 5 (`00005_tighten_schema_constraints.sql`), `ownership_fixture.sql`, all 3 DB tests in `services/api/cmd/server/db_test.go`, the Go `package main` split (`main.go`, `workouts.go`, `workout_sets.go`), and the `apps/web/src/App.tsx` split (`api.ts`, `workouts.ts`, `CreateWorkoutForm.tsx`, `useWorkoutDetail.ts`, `WorkoutDetail.tsx`) are complete.
- Ready to begin Milestone 2 exercise library and blocks. Contracts are in `PLAN.md`.

## Active exercise — Finalize Milestone 2 schema decisions before migration 6

Not started. Settle the 4 open decisions flagged in `PLAN.md` and record them there before writing migration 6:
1. Retry mechanism for custom exercises, blocks, and sets (`processed_operations` keyed by `(user_id, operation_id)` vs alternatives).
2. Custom exercise name uniqueness (duplicates / matching preset names allowed or rejected).
3. Deleted set position reuse (`max(position) + 1` vs persistent counter).
4. Block reorder event operation (`reorder` vs workout `update`) and revision (`workouts.revision` vs `block_order_revision`).

## Queued next steps

1. Write and test migration 6 (`preset_exercises`, `custom_exercises`, `workout_exercises`, `workout_sets` migration, and retry table if chosen).
2. Implement exercise library + block endpoints and UI, then nullable/completion fields, prefilling, and block reordering.

## Essential constraints

- Ownership is server-selected (`local-dev` until authentication).
- Allocate the per-user counter before entity lookup/writes; counter, entity, and event share one transaction. Retries/conflicts roll back provisional allocation.
- Enforce expected revisions; preserve the current weight representation.
- Keep reviews brief; broader database checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-16, reviewed Go `package main` split and full `apps/web/src/App.tsx` split (`api.ts`, `workouts.ts`, `CreateWorkoutForm.tsx`, `useWorkoutDetail.ts`, `WorkoutDetail.tsx`).
- Actual checks: 2026-12-16, `gofmt -l`, `go -C services/api vet ./...`, Go unit tests (3 DB tests skip without `TEST_DATABASE_URL`), and `vp check` in `apps/web` pass.
- User results: 2026-12-15, migration 5 `up`/`down`/`up` on `gym_app_test` and `go test -v -count=1 ./...` with `TEST_DATABASE_URL` passed.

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
