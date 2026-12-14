# Learning checkpoint

Updated: 2026-12-14.

## Current progress

- Milestone 1 editing/conflict recovery is complete (including full-list conflict reload and Cancel status cleanup).
- Milestone 2 workout-create retries are implemented end-to-end (server verified on schema version 4; web generates UUID v4 with plain-HTTP fallback and retains pending payloads across retryable failures). Remaining: Go cleanup, migration 5, fixture/automated DB tests, then splitting `main.go` and `App.tsx` before exercise blocks. Contracts and decisions are in `PLAN.md`.

## Active exercise — Go error logging, mod tidy, and UTC timestamps

Not started. In `services/api/cmd/server/main.go`:
- Log `lookupErr` before returning 500 in `createWorkout`, and unify all 500s in `createWorkout` to `"Could not create workout"`.
- Normalize scanned `time.Time` fields (`Workout.StartedAt`, `Workout.CreatedAt`, `WorkoutSet.CreatedAt`) to `.UTC()` right after `Scan` (before `json.Marshal` and JSON encoding).
- Run `go -C services/api mod tidy`, `go -C services/api vet ./...`, and `go -C services/api test ./...`.

## Queued fix exercises

One at a time.

1. Migration 5: rename constraint `original_name`; require nonblank `workouts.name`; check `change_log.entity_type`. Never edit applied migrations.
2. Fixture: build change-log payloads explicitly; comment that null `original_*` intentionally tests the unverifiable-retry 409.
3. Automate PostgreSQL handler checks, gated by `TEST_DATABASE_URL`.

## Essential constraints

- Ownership is server-selected (`local-dev` until authentication).
- Allocate the per-user counter before entity lookup/writes; counter, entity, and event share one transaction. Retries/conflicts roll back provisional allocation.
- Enforce expected revisions; preserve the current weight representation.
- Keep reviews brief; broader database checks belong at completed feature boundaries.

## Latest verification

- Actual checks: 2026-11-02, 19 handler/PostgreSQL requests passed (conflicts, ownership, normalization, edits, concurrency, counter/event preservation); migration 4 Up/Down verified. 2026-12-14, `vp check` (with strict TypeScript and type-aware lint) passes in `apps/web`.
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
