# Learning checkpoint

Updated: 2026-12-29.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, Go `package main` split, React `App.tsx` split, Milestone 2 schema design (`PLAN.md`), `processed_operations` helpers (`operations.go`), exercise library endpoints + DB tests (`exercises.go`, `db_test.go`), and `GET`/`POST`/`PUT .../order` workout exercise endpoints (`workout_exercises.go`, `main.go`).

## Active exercise — `workout_sets` API (`services/api/cmd/server/workout_sets.go`)

- **Done:** `listWorkoutSets` and `createWorkoutSet` use blocks. User wrote the lock, next-position, and block-revision SQL; agent wired it and wrote the DB tests. Update still uses `legacyWorkoutSet`/`legacyWorkoutSetRequest` and fails.
- **Next (user):** Review `createWorkoutSet`; answer: if step 4 failed, would the inserted set remain?
- **Then:** Set update in small steps (find the set through its block, `completed_at`, block revision bump), then rewrite `TestUpdateWorkoutSetConflictDB` and remove the legacy types. Agent adds idempotent client IDs to set creation (`processed_operations`).
- User prefers one small case at a time, with concrete example rows or pictures and a skeleton. Watch for: a block's ID is `id` in `workout_exercises`, `workout_exercise_id` in `workout_sets`.
- Note: `TestUpdateWorkoutSetConflictDB` expects the pre-migration-7 `workout_sets` schema until the queued `workout_sets` update; run other DB tests with `-run`.

## Queued next steps

1. User-led: update `workout_sets` API (and `TestUpdateWorkoutSetConflictDB`) for blocks, positions, nullable kg/reps, `completed_at`, and block revision bumps.
2. Agent-led: update web UI for exercise chooser, blocks, completion checkmarks, prefilling, and reordering.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Give concrete, plain-English instructions in small steps; keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- 2026-12-29: `gofmt`, `go vet`, and all Go tests except `TestUpdateWorkoutSetConflictDB` passed against `gym_app_test` (agent-run).
- 2026-12-17, user-reported: exercise list/create/update DB tests passed.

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
