# Learning checkpoint

Updated: 2026-12-14.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 workout-create retries are verified on the server (schema version 4). On web, `CreateWorkoutRequest` is typed, `"strict": true` is enabled, and Vite+ type-aware lint/type-checking passes cleanly. Next: `ApiError` across all fetch callers, then stable UUIDs and payload retention. Contracts and decisions are in `PLAN.md`.

## Active exercise — Throw ApiError with server message

Not started. Update `ApiError` in `apps/web/src/workoutSets.ts` to accept an optional server message (falling back to `Response status: ${status}`), add a small async helper to read/trim `response.text()`, and throw it on `!response.ok` across all fetch helpers in `workoutSets.ts` and `App.tsx`.

## Queued fix exercises

One at a time.

1. Add web workout-create UUID generation and pending payload retention (`crypto.randomUUID()` needs a secure context, so it fails over plain HTTP WSL IP).
2. Conflict reload replaces the whole set list; Cancel clears the update status.
3. Go: log `lookupErr`; use one "Could not create workout" message; `go mod tidy`; return scanned timestamps in UTC.
4. Migration 5: rename constraint `original_name`; require nonblank `workouts.name`; check `change_log.entity_type`. Never edit applied migrations.
5. Fixture: build change-log payloads explicitly; comment that null `original_*` intentionally tests the unverifiable-retry 409.
6. Automate PostgreSQL handler checks, gated by `TEST_DATABASE_URL`.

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
