# Learning checkpoint

Updated: 2026-12-31.

## Current progress

- Milestone 1 editing/conflict recovery is complete.
- Milestone 2 completed: workout-create retries, migrations 5–7, `processed_operations`, exercise library and workout exercise endpoints.
- Milestone 3 completed: set, block, and workout deletion, workout rename, and 404 on concurrent deletes, in the API and web app. All change-log events are kept for now (`PLAN.md`, Change-log retention).

## Active exercise — Milestone 5: backup files

- **Decided by the user:** Phone app first, for Android and iOS (tested on Android); offline, no account, manual backups. One backup file works in both apps, then opt-in sync; Google sign-in later (`PLAN.md`).
- **Done:** Expo SDK 58 app in `apps/mobile`. User wrote workout saving and deletion, numbered migrations, and the preset migration. Agent added exercises, sets, screens, and tests.
- **Phone editing committed:** user wrote deletion, renaming, and reordering; agent added UI and tests. Reordering unconfirmed on the phone.
- **Done:** Demo APK built with EAS and working on the user's phone (user-reported).
- **Next:** Manual backup files (`PLAN.md`, milestone 5). Start with a small slice: export all phone data as one versioned JSON file.
- **Later:** Drag to reorder exercises.
- Recheck later: which phones can sync after pruning (`pruned_through_sequence`).
- Recheck later: exercise names live only in `custom_exercises`; blocks store its ID.
- User prefers small cases with concrete example rows or pictures and a skeleton.

## Essential constraints

- Server-selected ownership (`local-dev` until auth); allocate per-user counter before writes in one transaction (rollback on retry/conflict).
- Enforce expected revisions; preserve current weight representation.
- Give concrete, plain-English instructions in small steps; keep reviews brief.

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
APK, from `apps/mobile`: `set -gx pnpm_config_strict_dep_builds false`, then `pnpm dlx eas-cli login`, `init`, `build --platform android --profile preview`.
