# Learning checkpoint

Updated: 2026-12-16.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 workout-create retries, Go cleanup, migration 5 (`00005_tighten_schema_constraints.sql`), `ownership_fixture.sql`, all 3 DB tests in `services/api/cmd/server/db_test.go`, and the `package main` file split (`main.go`, `workouts.go`, `workout_sets.go`) are complete.
- Next before Milestone 2 exercise library and blocks: split `apps/web/src/App.tsx`. Contracts and decisions are in `PLAN.md`.

## Active exercise — Split `apps/web/src/App.tsx`

Not started. Split `apps/web/src/App.tsx` into smaller modules with no behavior changes:
- `apps/web/src/workouts.ts`: `Workout`, `CreateWorkoutRequest`, `generateUuid`, and API helpers (`checkApiHealth`, `fetchWorkouts`, `fetchWorkout`, `createWorkout`), mirroring `workoutSets.ts`.
- `apps/web/src/CreateWorkoutForm.tsx`: workout-create form state (`workoutName`, `pendingCreate`, `isCreating`, `createStatus`) with an `onCreated` callback.
- `apps/web/src/useWorkoutDetail.ts` + `apps/web/src/WorkoutDetail.tsx`: selected workout/sets loading, add-set, edit-set, and 409 conflict-reload state and UI (preserving busy guards so switching workouts stays disabled during set saves/reloads).
- Verify with `vp check` in `apps/web`.

## Queued next steps

1. Start Milestone 2 exercise library and blocks (schema decisions, migrations, API, and UI per `PLAN.md`).

## Essential constraints

- Ownership is server-selected (`local-dev` until authentication).
- Allocate the per-user counter before entity lookup/writes; counter, entity, and event share one transaction. Retries/conflicts roll back provisional allocation.
- Enforce expected revisions; preserve the current weight representation.
- Keep reviews brief; broader database checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-16, reviewed `services/api/cmd/server/{main,workouts,workout_sets}.go` split.
- Actual checks: 2026-12-16, `gofmt -l`, `go -C services/api vet ./...`, and Go unit tests pass (3 DB tests skip cleanly without `TEST_DATABASE_URL`). 2026-12-14, `vp check` passes in `apps/web`.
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
