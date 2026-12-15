# Learning checkpoint

Updated: 2026-12-15.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 workout-create retries are complete across server and web, Go cleanup is done, migration 5 (`00005_tighten_schema_constraints.sql`) is written, `ownership_fixture.sql` builds explicit payloads, and `db_test.go` has `openTestPool`, `TestCreateWorkoutIdempotentRetryDB`, and `TestCreateWorkoutConflictAndOwnershipDB`. Remaining before splitting `main.go` and `App.tsx`: `TestUpdateWorkoutSetConflictDB` and a live Postgres test + migration 5 Up/Down run. Contracts and decisions are in `PLAN.md`.

## Active exercise — Add set-update conflict DB test & verify against Postgres

Not started. In `services/api/cmd/server/db_test.go`, add `TestUpdateWorkoutSetConflictDB(t *testing.T)`:
- Create a workout and a set (`201 Created`, revision 1).
- Update the set with `expected_revision: 1` -> `200 OK`, `revision == 2`.
- Update again with stale `expected_revision: 1` -> `409 Conflict`, and verify DB row keeps updated values/revision 2 and `change_log` stays at 3 events.
- Run `goose` up/down/up on `gym_app_test` and `TEST_DATABASE_URL=... go -C services/api test -v -count=1 ./...`.

## Queued fix exercises

1. Split `services/api/cmd/server/main.go` into multiple files within `package main` and split `apps/web/src/App.tsx` into smaller React components/hooks, then start Milestone 2 exercise library and blocks.

## Essential constraints

- Ownership is server-selected (`local-dev` until authentication).
- Allocate the per-user counter before entity lookup/writes; counter, entity, and event share one transaction. Retries/conflicts roll back provisional allocation.
- Enforce expected revisions; preserve the current weight representation.
- Keep reviews brief; broader database checks belong at completed feature boundaries.

## Latest verification

- Code review: 2026-12-14, migration 5 (`00005_tighten_schema_constraints.sql`) reviewed; apply and test `up`/`down`/`up` with Goose when Postgres is running.
- Actual checks: 2026-11-02, 19 handler/PostgreSQL requests passed (conflicts, ownership, normalization, edits, concurrency, counter/event preservation); migration 4 Up/Down verified. 2026-12-14, `vp check` (strict TS + type-aware lint) passes in `apps/web`. 2026-12-15, `go vet ./...` and `go test -v -count=1 ./...` pass in `services/api` (2 DB tests skip cleanly without `TEST_DATABASE_URL`).
- User results: Goose applied migration 4; milestone 1 browser flows and WSL listing verified.

## Startup

From root, separate terminals; user shell: Fish.

```fish
sudo docker compose up --wait db
set -gx DATABASE_URL 'postgres://gym_app:gym_app_dev@127.0.0.1:5432/gym_app?sslmode=disable'
goose -dir services/api/migrations postgres "$DATABASE_URL" up
go -C services/api run ./cmd/server
```

Web: `apps/web`, `vp run dev`. WSL: `vp run dev --host <WSL-IP> --port 5173 --strictPort` (IP: `hostname -I`); Windows direct IP works, localhost forwarding fails. Restart the Go API after Go changes.
