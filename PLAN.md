# Gym app stack with Vite+

## Summary

The phone app is the primary product: it stores everything on the device in SQLite and works offline. Synchronization is an opt-in feature that copies the data to a Go server with PostgreSQL, where the web app shows and edits all of it. The web app built so far is secondary. An optional account may later add encrypted cloud backups.

**Privacy first:** The app must be fully usable without an account or an internet connection. Backups are manual by default. Accounts and automatic backups are optional extras that the user turns on.

## Stack and development tooling

| Area | Choice |
|---|---|
| Website | React + TypeScript, CSS Modules |
| Web toolchain | [Vite+](https://viteplus.dev/guide/): Vite, Rolldown, Vitest, Oxlint, and Oxfmt |
| Web routing | TanStack Router |
| Web data fetching | TanStack Query with an in-memory cache |
| Backend | Go, standard-library `net/http`, and pgx |
| Server database | PostgreSQL on your own hardware |
| Authentication | None required; optional Google sign-in later (provider undecided) |
| Mobile app | React Native + Expo, Expo Router, and Metro |
| Mobile database | `expo-sqlite` |
| Charts | ECharts on web; Victory Native on mobile |
| Cloud backups | Private AWS S3 storage |

Use one repository with a pnpm workspace for web, mobile, and shared TypeScript packages. Keep the backend in its own Go module.

Use `vp dev`, `vp check`, `vp test`, and `vp build` for the website and shared TypeScript code. Enable type-aware linting and TypeScript checks. Use `vp run` to orchestrate Go, Expo, and other project tasks.

Expo retains its [Metro build pipeline](https://docs.expo.dev/guides/customizing-metro/). Mobile component tests use Jest, `jest-expo`, and React Native Testing Library; Go retains its native test tools.

## Application behavior and data flow

- **Planned features:** Workout logging, manual calories/macros, reusable meals, food search, barcode scanning, and progress dashboards. Deliver workout logging first, following the milestones below.
- **Workout logging:** Each workout contains exercise blocks with ordered sets. Record repetitions, weight in kilograms, and completion for each set, following the model below.
- **Web storage:** React calls the Go JSON API. PostgreSQL stores permanent fitness records; the browser holds temporary interface state.
- **Mobile storage:** Save immediately into SQLite. Existing local records remain usable when the home server or authentication services are unreachable.
- **Analytics:** Go queries PostgreSQL for web dashboards. Mobile calculates equivalent summaries from local SQLite. Share TypeScript models, validation, and pure calculations where applicable.
- **Custom synchronization:** Persist pending mobile operations, assign unique operation IDs, and acknowledge uploads so retries cannot duplicate records.
- **Change tracking:** All server writes feed a transactional, per-user change log. Download cursors and deletion records let mobile devices catch up after being offline.
- **Conflicts:** Check record revisions and preserve conflicting edits for explicit resolution.
- **Access control:** The server has one local user and must stay reachable only from this machine until device pairing exists (milestone 6). With optional accounts (milestone 9), Go verifies identity and enforces ownership for records, synchronization, and backups.
- **Manual backup:** The user downloads all of their data as a versioned JSON file and can open it in either the phone or the web app, with no account or connection needed. The file is not encrypted at first, so say so in the app.
- **Server recovery:** `pg_dump` and `pg_restore` remain a manual tool for the development database; a restore into a separate database has been verified.
- **Automatic cloud backups:** Off by default and only available with an account. Encrypt archives on the client using AES-GCM and a separate recovery key before uploading through temporary S3 URLs. Keep recovery keys off the server.

## Current database structure

The diagram reflects migrations 1–7 in `services/api/migrations`. `PK` means primary
key; `FK` means foreign key. Columns marked "nullable" may be null; all others are
required.

```mermaid
erDiagram
    workouts ||--o{ workout_exercises : "contains (same owner)"
    workout_exercises ||--o{ workout_sets : "contains (same owner)"
    preset_exercises |o--o{ workout_exercises : "selected by"
    custom_exercises |o--o{ workout_exercises : "selected by (same owner)"
    user_change_counters ||--o{ change_log : "tracks changes"

    workouts {
        uuid id PK
        text user_id
        text name
        timestamptz started_at
        timestamptz created_at
        bigint revision
        text original_name "nullable"
        timestamptz original_started_at "nullable"
    }

    workout_exercises {
        uuid id PK
        text user_id FK
        uuid workout_id FK
        uuid preset_exercise_id FK "nullable"
        uuid custom_exercise_id FK "nullable"
        integer position
        bigint revision
        timestamptz created_at
    }

    workout_sets {
        uuid id PK
        text user_id FK
        uuid workout_exercise_id FK
        integer position
        integer reps "nullable"
        float8 weight_kg "nullable"
        timestamptz completed_at "nullable"
        timestamptz created_at
        bigint revision
    }

    preset_exercises {
        uuid id PK
        text name
    }

    custom_exercises {
        uuid id PK
        text user_id
        text name
        bigint revision
        timestamptz created_at
        timestamptz archived_at "nullable"
    }

    processed_operations {
        text user_id PK
        uuid operation_id PK
        text request_hash
        text entity_type
        uuid entity_id
        timestamptz created_at
    }

    user_change_counters {
        text user_id PK
        bigint last_sequence
    }

    change_log {
        text user_id PK,FK
        bigint sequence PK
        text entity_type
        uuid entity_id
        text operation
        bigint revision
        jsonb payload
        timestamptz created_at
    }
```

- A workout has zero or more exercise blocks, and a block has zero or more sets.
  Composite foreign keys such as `(user_id, workout_id)` prevent a row from
  belonging to another user's workout, block, or custom exercise. None of them
  cascade, so deletes remove sets, then blocks, then the workout.
- Each block has exactly one of `preset_exercise_id` and `custom_exercise_id`.
- `original_name` and `original_started_at` are both null or both present. A set
  with `completed_at` must have reps and weight.
- Each change-log entry belongs to one user counter. Its composite primary key is
  `(user_id, sequence)`, so different users can have the same sequence number.
- `entity_type` and `entity_id` in `change_log` and `processed_operations` identify
  records in application code; they are not database foreign keys. There is no users
  table yet.
- `float8` is PostgreSQL's alias for `DOUBLE PRECISION`.

## Change-log retention

- Keep every `change_log` event for now. The expected volume is small, and
  `createWorkout` reads workout delete events to reject late create retries with 410.
- Before any pruning, add a per-user `pruned_through_sequence` to
  `user_change_counters`, updated in the same transaction as the pruning, and replace
  the 410 check with something that survives pruning.
- A client whose cursor is at or above `pruned_through_sequence` syncs normally. A
  client below it may have missed events and must download everything again, while
  keeping its unsent local changes. Build this in milestone 6.
- Delete events use the deleted record's last revision + 1. Deleting a block or
  workout logs one event: a block event lists `set_ids` and the new
  `workout_revision`; a workout event lists `exercise_ids` and `set_ids`.

## Workout logging model

- **Exercise library:** Provide a chooser containing shared, read-only preset exercises and the user's private custom exercises. Users can create an exercise and reuse it in future workouts. Both kinds have stable exercise IDs; the API permits selection only of presets or custom exercises belonging to the current user. Introduce exercise identity and selection with blocks in milestone 2.
- **Exercise tables:** Store presets in `preset_exercises` and user exercises in owner-scoped `custom_exercises`. A block has nullable `preset_exercise_id` and `custom_exercise_id`, with an owner-scoped foreign key `(user_id, custom_exercise_id)` and a check that exactly one is set. A single shared table cannot work: a composite foreign key cannot match preset rows whose `user_id` is null.
- **Custom exercise lifecycle:** Archive custom exercises (`archived_at`) instead of deleting them; archived exercises leave the chooser but keep their names and history in past workouts. Active custom exercise names (`archived_at IS NULL`) must be unique per user case-insensitively after trimming (`(user_id, lower(btrim(name))) WHERE archived_at IS NULL`); matching a preset name or reusing an archived custom exercise's name is allowed.
- **Exercise blocks:** Add an owner-scoped `workout_exercises` entity between workouts and sets. Each block has its own UUID, selected exercise ID, position, revision, and creation time. Exercise names live in the library; sets reference their block through an owner-scoped foreign key. Selecting a library exercise creates a new block. The same exercise may appear in multiple independent blocks within a workout; matching names or exercise IDs never automatically merge them.
- **Exercise names:** Display the current library name in every workout. Renaming a custom exercise updates its label in current and past workouts while keeping the same exercise ID, sets, and progress history. Store no separate name snapshot on blocks or sets. Use rename for corrections or relabeling the same exercise; create a new exercise for a different movement or variation. Presets remain read-only.
- **Ordering:** Exercise blocks can be reordered, carrying their sets with them. New blocks and sets append to the end of their respective lists. Sets cannot be moved within or between blocks; their stored positions stay fixed. Editing values or completion never changes order, including in old workouts. Deleting a set leaves a gap in stored positions; display set numbers as 1..n by sorted index. Use IDs as deterministic tie-breakers for equal positions.
- **Adding sets:** Prefill kg/reps from the preceding set in the same block, copying each field independently. With no preceding set, both fields start blank; copied blanks remain blank. The new set always starts unchecked, even if its source is completed. Copies remain independently editable.
- **Completion:** Unchecked sets may have blank or partially filled fields, represented by nullable kg/reps. Supplied values must be valid: positive integer reps and finite, nonnegative kg; `0 kg` differs from blank. Checking requires valid values in both fields; enforce this in the API and database. Filling fields does not automatically check a set. Unchecking preserves kg/reps.
- **Time:** Client-recorded `completed_at` stores the checkmark tap time; null means unchecked. Preserve it across ordinary value edits and retries, clear it when unchecking, and record a new tap time when checking again. Keep server `created_at` for ingestion time. History and charts use the parent workout's date (`started_at`), including when checking a set in an old workout. This replaces the planned per-set `performed_at` requirement for this scope.
- **Existing data:** Preserve the current set sequence (`created_at, id`) by migrating each contiguous run of matching exercise names into a block. Do not merge nonadjacent occurrences or differently spelled names, or automatically assign presets based on names alone. Give legacy exercises stable user-owned IDs while preserving existing names and independent blocks: map each distinct legacy name (grouped by `lower(btrim(exercise_name))` to satisfy active custom-name uniqueness, keeping the earliest spelling) to one custom exercise per user, shared by all its blocks and workouts, so milestone 7 history links them. Original block boundaries cannot be recovered reliably from flat data; adjacent same-name blocks cannot be distinguished. Mark existing sets completed with `completed_at = created_at`, an approximate legacy completion time.
- **Exercise history:** Defer history, charts, and the "Previous" column to milestone 7, using the stable exercise IDs established in milestone 2. "Previous" will show values from a previous workout; prefilling from the preceding set in the current block belongs in milestone 2.
- **Deletion conflicts:** Reject block deletion if the block or any of its sets changed since the client last reviewed them, including added or removed sets and value/completion edits. Show the latest contents and require a fresh delete action after review; preserve pending local edits and never automatically retry deletion with a newer revision. Check for changes and remove the block/sets in one transaction. To detect set changes, every set create, update, or delete locks its block and increments the block revision in the same transaction; block deletion then checks only the block's expected revision.
- **Workout deletion:** Check only `workouts.revision`. Renames and added, deleted, or reordered blocks reject a stale delete; set edits do not, because deleting a whole workout is a deliberate choice. Revisit this for offline deletes in milestone 6.

Reorder blocks in one transaction using the complete, duplicate-free block-ID list and the workout's expected revision. Reject stale revisions or a list that does not exactly match the workout's current blocks. Adding, deleting, or reordering blocks locks the workout row (`FOR UPDATE`) and increments `workouts.revision` so stale order revisions are invalidated. Record the complete resulting order and affected revisions in one change-log event so future offline clients can reproduce the change:

- **Event operation:** Extend `change_log.operation` to allow `reorder` (`'create', 'update', 'delete', 'reorder'`). Reorder events use `entity_type = 'workout'`, `entity_id = workout_id`, `operation = 'reorder'`, `revision = workouts.revision`, and a JSON payload containing the workout ID, new workout revision, and ordered block list (each block's `id`, `position`, and new `revision`).
- **Order revision:** Share `workouts.revision`. A concurrent workout rename (milestone 3) conflicts with a concurrent block reorder, which is accepted and handled through normal revision reload/retry.
- Positions may be equal (IDs break ties), so block positions need no unique constraint.

The server assigns set positions when appending (`COALESCE(MAX(position), 0) + 1` within the block); create requests carry no position. Deleting the last set allows its position to be reused by the next appended set, while surviving sets keep their stored positions fixed.

## Workout create retry contract

For valid create requests using the same user and client-supplied workout ID:

- **Same original create payload:** Return HTTP 200 with the current workout and
  its current revision, including any later edits. Keep its data, timestamps, and
  revision unchanged; create no additional workout or change-log event.
- **Different original create payload:** Return HTTP 409 Conflict with the generic
  error `Workout ID conflicts with this request`. Leave the existing workout
  unchanged and create no change-log event. Changing an existing workout requires
  a separate update request.

If the supplied ID belongs to another user, return the same HTTP 409 status and
generic error as a same-user payload mismatch. Return no workout or ownership
details, and change no workout data, revisions, or change-log events.

Allocate the per-user change sequence before entity lookups/writes as usual. A
retry or conflict must roll back that provisional allocation; only a new creation
commits the counter, workout, and create event together.

When `id` is omitted or null, keep the database-generated UUID fallback. Each
successful request creates a new workout and its create event; an identical retry
can therefore create a duplicate. Clients needing safe create retries must
generate an ID once and retain it across attempts. Do not deduplicate by workout
name or start time, since separate intentional workouts can share those values.

Clients retain the complete pending create body (`id`, `name`, and `started_at`)
across retries. Build it once for the initial submission, resend it after an
uncertain failure, and clear it after a successfully decoded HTTP 200/201 response.

Retry recognition after later edits must compare the request's `name` and
`started_at` with immutable original creation values for that user and workout ID.
Keep those original values available separately from the workout's current
editable values. A later rename must neither turn an original create retry into a
payload conflict nor be undone by that retry.

Compare names using exact string equality after the existing `strings.TrimSpace`
normalization. Surrounding whitespace does not cause a payload conflict; case and
internal whitespace remain significant.

Compare start times as instants with `time.Time.Equal`, so equivalent UTC offsets
match. Normalize incoming and retained original start times to UTC with fractional
seconds truncated to microsecond precision before storing or comparing them. This
matches the current pgx encoding and PostgreSQL's
[microsecond timestamp resolution](https://www.postgresql.org/docs/current/datatype-datetime.html).
Differences smaller than a microsecond within the same truncated value do not
cause a payload conflict.

Retain original creation values in internal `original_name` and
`original_started_at` columns on the workout row. New creates write the normalized
original values in the same transaction as the workout and its event; later edits
leave them unchanged. This keeps retry recognition independent of future
change-log pruning.

For existing workouts, populate these columns from a trustworthy original workout
create event for the same owner and workout ID. The event payload contains the
initial `name` and `started_at`; the current row may contain later edits and must
not be used to guess the original values.

Verify that the event metadata and payload identify the same owner and workout,
and describe initial revision 1. Require exactly one workout create event for that
owner and workout ID; multiple create events leave the original values unverified.

Backfill candidates require a nonempty JSON-string name and a JSON-string start
time containing a fixed date/time with `Z` or an explicit numeric UTC offset and
at most six fractional-second digits, matching the stored creation payloads.
Validate timestamp parsing before casting. Exclude relative/special inputs such
as `now` or `infinity`, and timestamps whose offset would have to be guessed.

If original creation values cannot be recovered reliably, leave both original
columns null. Never infer them from the current workout values. A valid create
request reusing that workout ID returns the same generic HTTP 409 conflict without
changing data, revisions, or events, since a matching original payload cannot be
verified. Ordinary reads and edits of the existing workout remain available.

Use nullable `TEXT` and `TIMESTAMPTZ` columns for the original name and start time,
with a constraint requiring both values to be present or both null. New API
creates must always supply both original values.

### Extending retries to other entities

Use a per-user `processed_operations` table keyed by `(user_id, operation_id)` for custom exercises, blocks, and sets instead of copying `original_*` columns onto every table. Each row stores `request_hash`, `entity_type`, `entity_id`, and `created_at`, written in the same transaction as the entity and change-log event and kept as long as the entity rows so milestone 6 synchronization can reuse it for updates, reorders, and deletes. Without it, retrying an update whose first attempt committed returns a 409 against the client's own write. Workouts keep their `original_*` columns unless the new mechanism replaces them.

## Delivery milestones

Work through each milestone as small learning exercises. Finish and verify the current exercise before starting the next architectural change.

1. **Finish editing a workout set.** Connect the existing edit form to the PUT helper, replace the saved row, and preserve drafts on failure. Add explicit stale-revision recovery that retains the draft while the user reloads the latest record. Verify persistence, failed saves, and stale edits before moving on.
2. **Establish exercise identity, blocks, and ordering.** Accept client-generated UUIDs for workouts, custom exercises, blocks, and sets; generate each ID once and retain it across create retries. Presets retain stable seeded IDs. Keep database-generated UUIDs as a fallback. A successful retry must not create another record or change-log event, and reusing an ID must never overwrite a record or disclose another user's data. Define how different create payloads using the same ID are rejected. Start with ID/retry handling. Before expanding the API and UI with exercises and blocks, split `services/api/cmd/server/main.go` into multiple files within `package main` and break `apps/web/src/App.tsx` into smaller React components and hooks (leaving separate Go package extraction for milestone 7). Then introduce preset/custom exercise selection, custom exercise renaming, blocks, explicit block/set positions, and the migration above. Next add nullable fields, completion validation/checkmarks, and add-set prefilling; then implement block reordering. Preserve owner-scoped relationships and transactional change tracking throughout, including custom exercise changes.
3. **Complete workout logging.** Add set/block deletion and workout rename/delete. Deleting a block removes its sets in the same transaction and must reject changes the client has not reviewed, as described above. Record deletions transactionally so future offline clients can learn about every removed record, including blocks and sets removed with a workout. Define how deletion history is retained and how an old client recovers if its download cursor expires. Detect expired cursors with a per-user watermark such as `pruned_through_sequence` on `user_change_counters`, not `MIN(sequence)`, which fails once all older rows are pruned. Define delete-event revisions and payloads within the existing `revision > 0` and JSON-object checks. List endpoints check that the workout exists after loading its blocks or sets, so a concurrent delete returns 404 rather than an empty list. Verify ownership and change-log behavior.
4. **Log workouts on the phone, offline.** Add the Expo app to the workspace with an SQLite schema and migrations matching the workout logging model. Start with one workout that survives an app restart, then add blocks, sets, completion, ordering, renaming, and deletion. Generate IDs on the device so records keep them when synchronized later. A pending-operation queue waits until milestone 6: before the first synchronization the server knows nothing, so uploading the current rows is enough. No account or connection is involved.
5. **Add backup files shared by the phone and the web.** Both apps can download all data as one versioned JSON file and open a file made by the other, with no account or connection between them. Export from one consistent snapshot. On import, validate the whole file before writing, then write in one transaction (SQLite on the phone, a Go endpoint on the server). Start with an import that replaces all data after a clear warning; consider merging later. Keep record IDs so synchronization still recognises the records, and define how a replacing import affects revisions, the change log, and pending operations. Verify round trips phone to web and back.
6. **Synchronize the phone and the web.** Make it opt-in. Start with the phone and your own Go server on the home network, so all phone data appears on the web and web edits reach the phone. Before the server accepts connections from other devices, add device pairing with a revocable token, an `http.Server` with timeouts, a configurable listen address, and transport encryption. Upload all current rows at the first synchronization, and from then on write each phone change and its entry in a durable pending-operation queue in one transaction. Then add upload deduplication, download cursors, deletion handling, and revision checks. Preserve unsynced edits during conflicts; start with explicit reload/reapply choices before considering a richer resolution interface. Verify offline edits and interrupted retries against the existing server contracts. Define what happens to data already on both sides at the first synchronization.
7. **Add exercise history and workout dashboards.** Use the preset/custom exercise identities established in milestone 2 to add exercise history, the "Previous" column, and progress views. Keep repeated blocks independent when they link to the same exercise. Adopt TanStack Query as server-state handling grows and TanStack Router when adding screens. Extract Go packages when responsibilities become clear. Define analytics using shared inputs and expected outputs that both server and mobile implementations can test.
8. **Add nutrition in stages.** Start with manual calories/macros and reusable meals. Select a food data source after checking coverage and privacy requirements, then add search, barcode lookup, and caching for mobile offline use.
9. **Add optional accounts and automatic cloud backups.** Add Google sign-in as an opt-in for synchronizing away from home, choosing between a hosted provider and direct Google OpenID Connect with privacy in mind. Define how existing local data and paired devices are attached to a new account; signing out or switching accounts must not delete or mix local data. Before exposing the API to the internet, verify account isolation and add TLS, graceful shutdown, and CORS or CSRF protection matching how tokens travel. Then offer an automatic-backup setting, off by default, that uploads the milestone 5 archives encrypted with AES-GCM. Specify the client responsible for encryption, recovery-key handling, and nonce management first. If recovery keys are passphrases, derive keys with Argon2id or PBKDF2 and a per-archive salt, and bind archive version metadata as additional data. Web Crypto requires a secure context.

Weight representation remains unchanged during the edit exercise. Before dashboards and mobile calculations, decide the supported precision and representation across PostgreSQL, Go, TypeScript, and SQLite; changing only the PostgreSQL column does not settle calculation behavior. Normalize `-0` to `0` as part of that decision.

## Validation, delivery, and defaults

- Verify preset/custom exercise selection and visibility, custom rename propagation to past workouts, stable exercise IDs, repeated exercise blocks, atomic block reorders, fixed set order after edits/deletions, completion validation, independent add-set copies, migration order/completion preservation, and rejection of stale block deletions.
- Test offline edits, interrupted synchronization, duplicate retries, conflicting edits, deletions, migrations, and account isolation.
- Test import/export round trips and backup restoration, including corrupted archives and incorrect recovery keys.
- Run `vp check`, `vp test`, `vp build`, Playwright browser tests, mobile component tests, and Go tests as appropriate.
- Benchmark with 50,000 workout sets and 50,000 food entries. Initial targets: mobile saves under 100 ms and standard charts under one second after data retrieval. Measure server queries and network latency separately.
- Deliver the phone app next, then synchronization with the web. Start with Android; the Expo architecture supports iOS later.
- Keep accounts and cloud backups optional. The web app needs the Go server; the phone app works entirely on the device.
- Treat Samsung health integration as a later feasibility project, retaining your requirement to avoid Samsung or Google health-data uploads.
