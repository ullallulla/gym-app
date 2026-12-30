# Learning checkpoint

Updated: 2026-12-30.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, Go `package main` split, React `App.tsx` split, Milestone 2 schema design (`PLAN.md`), `processed_operations` helpers (`operations.go`), exercise library endpoints + DB tests (`exercises.go`, `db_test.go`), and `GET`/`POST`/`PUT .../order` workout exercise endpoints (`workout_exercises.go`, `main.go`).

## Active exercise — review web slice 7 (`RenameExerciseForm.tsx`, `handleRenameExercise`)

- **Done:** Milestone 2 features: `workout_sets` API, and web slices for blocks, sets, completion, exercise chooser, custom exercise create/rename, and reordering. User explained safe-retry IDs, the unique index, and why a new revision must come with its data.
- **Next (user):** Answer: renaming updates past workouts too; which table stores the name, and why do blocks not need changing?
- **Then (user):** Milestone 3, set deletion: lock the block, check the set revision, delete, bump the block revision, and log a `delete` event.
- User prefers one small case at a time, with concrete example rows or pictures and a skeleton.

## Queued next steps

1. Bring the database diagram in `PLAN.md` up to date with migrations 6–7.
2. Decide the delete-event revision and payload before writing set deletion.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Give concrete, plain-English instructions in small steps; keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- 2026-12-29: `gofmt`, `go vet`, and all Go tests passed against `gym_app_test` (agent-run).
- 2026-12-30: `vp check` and `vp run build` passed in `apps/web` (agent-run). `vp check` at the root fails only on existing formatting in `PLAN.md` and `package.json`.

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
