# Learning checkpoint

Updated: 2026-12-14.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 workout-create retries are complete across server and web, and Go error logging/messages, `go mod tidy`, and UTC timestamp normalization are done. Remaining queued fixes: migration 5, fixture cleanup, automated DB tests; then splitting `main.go` and `App.tsx` before exercise blocks. Contracts and decisions are in `PLAN.md`.

## Active exercise — Migration 5: tighten schema constraints

Not started. Create `services/api/migrations/00005_tighten_schema_constraints.sql` (never edit applied migrations 1–4) with `-- +goose Up` and reversible `-- +goose Down`:
- Rename `workouts` constraint `original_name` to a descriptive name (e.g. `workouts_original_fields_pair_check`).
- Add a nonblank check on `workouts.name` (`length(btrim(name)) > 0`, matching `workout_sets.exercise_name`).
- Add a check on `change_log.entity_type` (`entity_type IN ('workout', 'workout_set')`).

## Queued fix exercises

One at a time.

1. Fixture: build change-log payloads explicitly; comment that null `original_*` intentionally tests the unverifiable-retry 409.
2. Automate PostgreSQL handler checks, gated by `TEST_DATABASE_URL`.

## Essential constraints

- Ownership is server-selected (`local-dev` until authentication).
- Allocate the per-user counter before entity lookup/writes; counter, entity, and event share one transaction. Retries/conflicts roll back provisional allocation.
- Enforce expected revisions; preserve the current weight representation.
- Keep reviews brief; broader database checks belong at completed feature boundaries.

## Latest verification

- Actual checks: 2026-11-02, 19 handler/PostgreSQL requests passed (conflicts, ownership, normalization, edits, concurrency, counter/event preservation); migration 4 Up/Down verified. 2026-12-14, `vp check` (strict TS + type-aware lint) passes in `apps/web`; `go vet ./...` and `go test -count=1 ./...` pass in `services/api`.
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
