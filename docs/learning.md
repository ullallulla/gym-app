# Learning checkpoint

Updated: 2026-12-31.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7 (`00006_add_exercises_and_processed_operations.sql`, `00007_add_workout_exercises.sql`), `processed_operations` helpers (`operations.go`), exercise library endpoints + DB tests (`exercises.go`, `db_test.go`), and `GET`/`POST`/`PUT .../order` workout exercise endpoints (`workout_exercises.go`, `main.go`).

- Milestone 3 completed: set, block, and workout deletion, workout rename, and 404 on concurrent deletes, in the API and web app. All change-log events are kept for now (`PLAN.md`, Change-log retention).

## Active exercise — Milestone 4: deleting on the phone

- **Decided by the user:** Phone app first, for Android and iOS (tested on Android); offline, no account, manual backups. One backup file works in both apps, then opt-in sync; Google sign-in later (`PLAN.md`).
- **Done:** Expo SDK 58 app in `apps/mobile`. User wrote workout saving and deletion, numbered migrations, and the preset migration. Agent added custom exercises, blocks, sets, foreign keys, the workout screen, and SQLite tests.
- **Done, confirmed by user on the phone:** logging a workout, restarting, renaming workouts, deleting workouts and exercises. User wrote exercise reordering; agent added buttons and tests.
- **Next (user):** Try reordering on the phone; phone editing is then complete.
- **Then:** Manual backups, in small slices.
- Recheck later: which phones can sync after pruning (`pruned_through_sequence`).
- Recheck later: exercise names live only in `custom_exercises`; blocks store its ID.
- User prefers small cases with concrete example rows or pictures and a skeleton.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Give concrete, plain-English instructions in small steps; keep reviews brief; broader DB checks belong at completed feature boundaries.

## Latest verification

- 2026-12-31: Phone app tests and type check passed, including reordering (agent-run).
- 2026-12-30: All Go tests passed against `gym_app_test`, including workout deletion (agent-run).
- 2026-12-30: Web `vp check` and build passed (agent-run).

## Startup

From root, separate terminals; user shell: Fish.

```fish
sudo docker compose up --wait db
set -gx DATABASE_URL 'postgres://gym_app:gym_app_dev@127.0.0.1:5432/gym_app?sslmode=disable'
goose -dir services/api/migrations postgres "$DATABASE_URL" up
go -C services/api run ./cmd/server
```

Test DB: `set -gx TEST_DATABASE_URL 'postgres://gym_app:gym_app_dev@127.0.0.1:5432/gym_app_test?sslmode=disable'`, then `go -C services/api test -v -count=1 ./...`.
Phone: `apps/mobile`, `pnpm start`, scan with Expo Go. Web: `apps/web`, `vp run dev`. WSL: `vp run dev --host <WSL-IP> --port 5173 --strictPort` (IP: `hostname -I`). Restart Go API after Go changes.
