# Learning checkpoint

Updated: 2026-12-30.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `ownership_fixture.sql`, Go `package main` split, React `App.tsx` split, Milestone 2 schema design (`PLAN.md`), `processed_operations` helpers (`operations.go`), exercise library endpoints + DB tests (`exercises.go`, `db_test.go`), and `GET`/`POST`/`PUT .../order` workout exercise endpoints (`workout_exercises.go`, `main.go`).

## Active exercise — review web slice 4 (`apps/web/src/AddExerciseForm.tsx`, `handleAddExercise`)

- **Done:** `workout_sets` API; web slices for blocks and editing, "Add set", completion checkbox, and choosing an exercise to add. User explained safe-retry IDs and stale revisions.
- **Next (user):** Answer: what happens if you add Bench Press twice on purpose, and why is that not treated as a retry?
- **Then (agent):** Slice 5: create a custom exercise from the chooser.
- User prefers one small case at a time, with concrete example rows or pictures and a skeleton.

## Queued next steps

1. Agent-led web slice: reorder exercise blocks (`PUT .../exercises/order`; the web app must track the workout revision, which adding a block raises).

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
