package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("create test pool %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	if _, err := pool.Exec(ctx, "TRUNCATE change_log, workout_sets, workouts, user_change_counters, workout_exercises, custom_exercises, processed_operations"); err != nil {
		t.Fatalf("reset test database: %v", err)
	}

	return pool
}

func doJSON(t *testing.T,
	handler http.HandlerFunc,
	method, path, body string,
	pathValues map[string]string,
	wantStatus int,
) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))

	for name, value := range pathValues {
		req.SetPathValue(name, value)
	}

	handler(rec, req)

	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status = %d, want %d (body: %s)",
			method, path, rec.Code, wantStatus, rec.Body.String())
	}
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var v T

	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode %T response: %v", v, err)
	}

	return v
}

func TestCreateWorkoutIdempotentRetryDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "11111111-1111-4111-8111-111111111111"
	body := `{"id":"` + workoutID + `","name":"Push day","started_at":"2026-12-14T18:00:00Z"}`

	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/workouts", strings.NewReader(body))
	app.createWorkout(rec1, req1)

	if rec1.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d (body: %s)", rec1.Code, http.StatusCreated, rec1.Body.String())
	}

	var first Workout
	if err := json.NewDecoder(rec1.Body).Decode(&first); err != nil {
		t.Fatalf("decode first response: %v", err)
	}

	if first.ID != workoutID || first.Revision != 1 {
		t.Fatalf("first workout = (%s, rev %d), want (%s, rev 1)", first.ID, first.Revision, workoutID)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/workouts", strings.NewReader(body))
	app.createWorkout(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("retry status = %d, want %d (body: %s)", rec2.Code, http.StatusOK, rec2.Body.String())
	}

	var retry Workout
	if err := json.NewDecoder(rec2.Body).Decode(&retry); err != nil {
		t.Fatalf("decode retry response: %v", err)
	}
	if retry.ID != first.ID || retry.Revision != first.Revision {
		t.Fatalf("retry workout = (%s, rev %d), want (%s, rev %d)", retry.ID, retry.Revision, first.ID, first.Revision)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var workoutCount, eventCount int
	var lastSequence int64
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM workouts").Scan(&workoutCount); err != nil {
		t.Fatalf("count workouts: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT last_sequence FROM user_change_counters WHERE user_id = $1", "local-dev").Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}

	if workoutCount != 1 || eventCount != 1 || lastSequence != 1 {
		t.Fatalf("got workouts=%d events=%d last_sequence=%d, want 1, 1, 1", workoutCount, eventCount, lastSequence)
	}

}

func TestCreateWorkoutConflictAndOwnershipDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "22222222-2222-4222-8222-222222222222"
	body := `{"id":"` + workoutID + `","name":"Push day","started_at":"2026-12-14T18:00:00Z"}`

	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/workouts", strings.NewReader(body))
	app.createWorkout(rec1, req1)

	if rec1.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d (body: %s)", rec1.Code, http.StatusCreated, rec1.Body.String())
	}

	body2 := `{"id":"` + workoutID + `","name":"Leg day","started_at":"2026-12-14T18:00:00Z"}`

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/workouts", strings.NewReader(body2))
	app.createWorkout(rec2, req2)

	if rec2.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want %d (body: %s)", rec2.Code, http.StatusConflict, rec2.Body.String())
	}

	wantBody := "Workout ID conflicts with this request\n"
	if rec2.Body.String() != wantBody {
		t.Fatalf("conflict body = %q, want %q", rec2.Body.String(), wantBody)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var workoutCount, eventCount int
	var lastSequence int64
	var workoutName string
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM workouts").Scan(&workoutCount); err != nil {
		t.Fatalf("count workouts: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT last_sequence FROM user_change_counters WHERE user_id = $1", "local-dev").Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT name FROM workouts WHERE id = $1", workoutID).Scan(&workoutName); err != nil {
		t.Fatalf("read workout name: %v", err)
	}

	if workoutCount != 1 || eventCount != 1 || lastSequence != 1 {
		t.Fatalf("got workouts=%d events=%d last_sequence=%d, want 1, 1, 1", workoutCount, eventCount, lastSequence)
	}

	if workoutName != "Push day" {
		t.Fatalf("got name=%v, want %v", workoutName, "Push day")
	}

	otherID := "33333333-3333-4333-8333-333333333333"
	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (id, user_id, name, started_at) VALUES ($1, $2, $3, $4)`,
		otherID, "other-user", "Private", "2026-12-14T18:00:00Z",
	); err != nil {
		t.Fatalf("insert other user's workout: %v", err)
	}

	body3 := `{"id":"` + otherID + `","name":"Private","started_at":"2026-12-14T18:00:00Z"}`
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/workouts", strings.NewReader(body3))
	app.createWorkout(rec3, req3)

	if rec3.Code != http.StatusConflict {
		t.Fatalf("ownership conflict status = %d, want %d (body: %s)", rec3.Code, http.StatusConflict, rec3.Body.String())
	}
	if rec3.Body.String() != wantBody {
		t.Fatalf("ownership conflict body = %q, want %q", rec3.Body.String(), wantBody)
	}

	var otherName string
	if err := pool.QueryRow(ctx, "SELECT name FROM workouts WHERE id = $1 AND user_id = $2", otherID, "other-user").Scan(&otherName); err != nil {
		t.Fatalf("read other user's workout: %v", err)
	}
	if otherName != "Private" {
		t.Fatalf("other user's workout name = %q, want %q", otherName, "Private")
	}

	if err := pool.QueryRow(ctx, "SELECT last_sequence FROM user_change_counters WHERE user_id = $1", "local-dev").Scan(&lastSequence); err != nil {
		t.Fatalf("read counter after ownership conflict: %v", err)
	}
	if lastSequence != 1 {
		t.Fatalf("last_sequence = %d, want 1", lastSequence)
	}
}

func TestUpdateWorkoutDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `
		INSERT INTO workouts (id, user_id, name, started_at)
		VALUES ($1, 'other-user', 'Private', now())
	`, testOtherWorkoutID); err != nil {
		t.Fatalf("insert other user's workout: %v", err)
	}

	createBody := fmt.Sprintf(`{"id":%q,"name":"Push day","started_at":"2026-12-29T18:00:00Z"}`, testWorkoutID)
	created := decodeBody[Workout](t, doJSON(t, app.createWorkout, http.MethodPost, "/api/workouts",
		createBody, nil, http.StatusCreated))

	rename := func(workoutID, name string, revision, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		return doJSON(t, app.updateWorkout, http.MethodPut, "/api/workouts/"+workoutID,
			fmt.Sprintf(`{"name":%q,"expected_revision":%d}`, name, revision),
			map[string]string{"id": workoutID}, wantStatus)
	}

	want := created
	want.Name = "Heavy push"
	want.Revision = 2
	if renamed := decodeBody[Workout](t, rename(testWorkoutID, "  Heavy push  ", 1, http.StatusOK)); renamed != want {
		t.Fatalf("renamed workout = %+v, want %+v", renamed, want)
	}

	assertRenamedOnce := func(after string) {
		t.Helper()
		var name, originalName string
		var revision, lastSequence int64
		var updateEvents int
		if err := pool.QueryRow(ctx, `
			SELECT name, original_name, revision,
				(SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev'),
				(SELECT COUNT(*) FROM change_log
					WHERE user_id = 'local-dev' AND sequence = 2 AND entity_type = 'workout' AND entity_id = $1
						AND operation = 'update' AND revision = 2 AND payload->>'name' = 'Heavy push')
			FROM workouts
			WHERE id = $1
		`, testWorkoutID).Scan(&name, &originalName, &revision, &lastSequence, &updateEvents); err != nil {
			t.Fatalf("read workout after %s: %v", after, err)
		}
		if name != "Heavy push" || originalName != "Push day" || revision != 2 || lastSequence != 2 || updateEvents != 1 {
			t.Fatalf("after %s: name=%q original=%q revision=%d last_sequence=%d update events=%d, want Heavy push, Push day, 2, 2, 1",
				after, name, originalName, revision, lastSequence, updateEvents)
		}
	}
	assertRenamedOnce("rename")

	rename(testWorkoutID, "Too late", 1, http.StatusConflict)
	assertRenamedOnce("stale rename")
	rename(testOtherWorkoutID, "Stolen", 1, http.StatusNotFound)
	assertRenamedOnce("other user's workout")

	// Retrying the original create must return the renamed workout.
	if retried := decodeBody[Workout](t, doJSON(t, app.createWorkout, http.MethodPost, "/api/workouts",
		createBody, nil, http.StatusOK)); retried != want {
		t.Fatalf("retried create = %+v, want %+v", retried, want)
	}
	assertRenamedOnce("create retry")
}

const (
	testWorkoutID       = "11111111-1111-4111-8111-111111111111"
	testSecondWorkoutID = "22222222-2222-4222-8222-222222222222"
	testOtherWorkoutID  = "33333333-3333-4333-8333-333333333333"
	testBlockID         = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	testOtherBlockID    = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	testSetID           = "44444444-4444-4444-8444-444444444444"
	testOtherSetID      = "55555555-5555-4555-8555-555555555555"
)

func seedWorkoutSets(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (id, user_id, name, started_at)
		VALUES ($1, 'local-dev', 'Push day', now()),
			($2, 'local-dev', 'Pull day', now()),
			($3, 'other-user', 'Private', now())`,
		testWorkoutID, testSecondWorkoutID, testOtherWorkoutID,
	); err != nil {
		t.Fatalf("insert workouts: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		SELECT b.id, b.user_id, b.workout_id, (SELECT id FROM preset_exercises ORDER BY name LIMIT 1), 1
		FROM (VALUES
			($1::uuid, 'local-dev', $3::uuid),
			($2::uuid, 'other-user', $4::uuid)
		) AS b (id, user_id, workout_id)`,
		testBlockID, testOtherBlockID, testWorkoutID, testOtherWorkoutID,
	); err != nil {
		t.Fatalf("insert workout exercises: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_sets (id, user_id, workout_exercise_id, position, reps, weight_kg)
		VALUES ($1, 'local-dev', $3, 1, 10, 60), ($2, 'other-user', $4, 1, 5, 100)`,
		testSetID, testOtherSetID, testBlockID, testOtherBlockID,
	); err != nil {
		t.Fatalf("insert workout sets: %v", err)
	}
}

func TestUpdateWorkoutSetDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID, secondWorkoutID, otherWorkoutID, blockID, setID, otherSetID := testWorkoutID, testSecondWorkoutID, testOtherWorkoutID, testBlockID, testSetID, testOtherSetID

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	seedWorkoutSets(t, ctx, pool)

	update := func(workoutID, setID, body string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		return doJSON(t, app.updateWorkoutSet, http.MethodPut, "/api/workouts/"+workoutID+"/sets/"+setID,
			body, map[string]string{"id": workoutID, "setID": setID}, wantStatus)
	}

	completedAt := time.Date(2026, 12, 29, 18, 5, 0, 0, time.UTC)
	completed := decodeBody[WorkoutSet](t, update(workoutID, setID,
		`{"reps":8,"weight_kg":62.5,"completed_at":"2026-12-29T18:05:00Z","expected_revision":1}`, http.StatusOK))
	if completed.WorkoutExerciseID != blockID || completed.Position != 1 || completed.Revision != 2 ||
		completed.Reps == nil || *completed.Reps != 8 || completed.WeightKg == nil || *completed.WeightKg != 62.5 ||
		completed.CompletedAt == nil || !completed.CompletedAt.Equal(completedAt) {
		t.Fatalf("completed set = %+v, want position 1, revision 2, 8 reps, 62.5 kg, completed at %s", completed, completedAt)
	}

	// Unchecking clears the time but keeps the values.
	unchecked := decodeBody[WorkoutSet](t, update(workoutID, setID,
		`{"reps":8,"weight_kg":62.5,"completed_at":null,"expected_revision":2}`, http.StatusOK))
	if unchecked.Revision != 3 || unchecked.Reps == nil || *unchecked.Reps != 8 || unchecked.CompletedAt != nil {
		t.Fatalf("unchecked set = %+v, want revision 3, 8 reps, not completed", unchecked)
	}

	assertTwoUpdates := func(after string) {
		t.Helper()
		var setRevision, blockRevision, lastSequence int64
		var reps, updateEvents int
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT revision FROM workout_sets WHERE id = $1),
			(SELECT reps FROM workout_sets WHERE id = $1),
			(SELECT revision FROM workout_exercises WHERE id = $2),
			(SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev'),
			(SELECT COUNT(*) FROM change_log WHERE entity_type = 'workout_set' AND operation = 'update')`, setID, blockID,
		).Scan(&setRevision, &reps, &blockRevision, &lastSequence, &updateEvents); err != nil {
			t.Fatalf("read counters after %s: %v", after, err)
		}
		if setRevision != 3 || reps != 8 || blockRevision != 3 || lastSequence != 2 || updateEvents != 2 {
			t.Fatalf("after %s: set revision=%d reps=%d block revision=%d last_sequence=%d update events=%d, want 3, 8, 3, 2, 2",
				after, setRevision, reps, blockRevision, lastSequence, updateEvents)
		}
	}
	assertTwoUpdates("two updates")

	rejected := []struct {
		name, workoutID, setID string
		revision               int
		wantStatus             int
	}{
		{"stale revision", workoutID, setID, 1, http.StatusConflict},
		{"other user's set", otherWorkoutID, otherSetID, 1, http.StatusNotFound},
		{"other user's set through own workout", workoutID, otherSetID, 1, http.StatusNotFound},
		{"own set through wrong workout", secondWorkoutID, setID, 3, http.StatusNotFound},
	}
	for _, tc := range rejected {
		update(tc.workoutID, tc.setID, fmt.Sprintf(`{"reps":1,"weight_kg":1,"expected_revision":%d}`, tc.revision), tc.wantStatus)
		assertTwoUpdates(tc.name)
	}
}

func TestDeleteWorkoutSetDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	seedWorkoutSets(t, ctx, pool)
	if _, err := pool.Exec(ctx, `UPDATE workout_sets SET revision = 2 WHERE id = $1`, testSetID); err != nil {
		t.Fatalf("set starting revision: %v", err)
	}

	remove := func(workoutID, setID string, revision, wantStatus int) {
		t.Helper()
		doJSON(t, app.deleteWorkoutSet, http.MethodDelete,
			fmt.Sprintf("/api/workouts/%s/sets/%s?expected_revision=%d", workoutID, setID, revision),
			"", map[string]string{"id": workoutID, "setID": setID}, wantStatus)
	}

	assertState := func(after string, wantSets int, wantBlockRevision, wantSequence int64, wantEvents int) {
		t.Helper()
		var sets, events int
		var blockRevision, sequence int64
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT COUNT(*) FROM workout_sets),
			(SELECT revision FROM workout_exercises WHERE id = $1),
			COALESCE((SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev'), 0),
			(SELECT COUNT(*) FROM change_log WHERE operation = 'delete')`, testBlockID,
		).Scan(&sets, &blockRevision, &sequence, &events); err != nil {
			t.Fatalf("read state after %s: %v", after, err)
		}
		if sets != wantSets || blockRevision != wantBlockRevision || sequence != wantSequence || events != wantEvents {
			t.Fatalf("after %s: sets=%d block revision=%d last_sequence=%d delete events=%d, want %d, %d, %d, %d",
				after, sets, blockRevision, sequence, events, wantSets, wantBlockRevision, wantSequence, wantEvents)
		}
	}

	rejected := []struct {
		name, workoutID, setID string
		revision, wantStatus   int
	}{
		{"stale revision", testWorkoutID, testSetID, 1, http.StatusConflict},
		{"other user's set", testOtherWorkoutID, testOtherSetID, 1, http.StatusNotFound},
		{"other user's set through own workout", testWorkoutID, testOtherSetID, 1, http.StatusNotFound},
		{"own set through wrong workout", testSecondWorkoutID, testSetID, 2, http.StatusNotFound},
	}
	for _, tc := range rejected {
		remove(tc.workoutID, tc.setID, tc.revision, tc.wantStatus)
		assertState(tc.name, 2, 1, 0, 0)
	}

	// An event already using sequence 1 makes the handler's change-log insert fail.
	if _, err := pool.Exec(ctx, `INSERT INTO user_change_counters (user_id, last_sequence) VALUES ('local-dev', 0)`); err != nil {
		t.Fatalf("insert counter: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO change_log
		(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ('local-dev', 1, 'workout', $1, 'create', 1, '{}')`, testWorkoutID); err != nil {
		t.Fatalf("insert blocking event: %v", err)
	}
	remove(testWorkoutID, testSetID, 2, http.StatusInternalServerError)
	assertState("failed event insert", 2, 1, 0, 0)
	if _, err := pool.Exec(ctx, `DELETE FROM change_log`); err != nil {
		t.Fatalf("remove blocking event: %v", err)
	}

	remove(testWorkoutID, testSetID, 2, http.StatusNoContent)
	assertState("delete", 1, 2, 1, 1)

	var eventRevision int64
	var payloadMatches bool
	if err := pool.QueryRow(ctx, `
		SELECT revision, payload = jsonb_build_object('id', $1::text, 'workout_exercise_id', $2::text)
		FROM change_log
		WHERE user_id = 'local-dev' AND sequence = 1 AND entity_type = 'workout_set' AND entity_id = $1::text::uuid
	`, testSetID, testBlockID).Scan(&eventRevision, &payloadMatches); err != nil {
		t.Fatalf("read delete event: %v", err)
	}
	if eventRevision != 3 || !payloadMatches {
		t.Fatalf("delete event revision=%d payload matches=%t, want 3, true", eventRevision, payloadMatches)
	}

	remove(testWorkoutID, testSetID, 2, http.StatusNotFound)
	assertState("repeated delete", 1, 2, 1, 1)

	// Retrying the original create must not bring a deleted set back.
	newSetID := "66666666-6666-4666-8666-666666666666"
	body := fmt.Sprintf(`{"id":%q,"workout_exercise_id":%q,"reps":5,"weight_kg":50}`, newSetID, testBlockID)
	create := func(wantStatus int) {
		t.Helper()
		doJSON(t, app.createWorkoutSet, http.MethodPost, "/api/workouts/"+testWorkoutID+"/sets",
			body, map[string]string{"id": testWorkoutID}, wantStatus)
	}
	create(http.StatusCreated)
	remove(testWorkoutID, newSetID, 1, http.StatusNoContent)
	create(http.StatusGone)
	assertState("create retry after delete", 1, 4, 3, 2)
}

func TestListExercisesDB(t *testing.T) {
	pool := openTestPool(t)
	app := application{pool: pool}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `
		INSERT INTO custom_exercises (user_id, name, archived_at) VALUES
			('local-dev', 'Zottman curl', NULL),
			('local-dev', 'cable fly', NULL),
			('local-dev', 'Old exercise', now()),
			('other-user', 'Private exercise', NULL)
	`); err != nil {
		t.Fatalf("seed custom exercises: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/exercises", nil)
	app.listExercises(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response ExerciseLibraryResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode exercises response: %v", err)
	}

	if len(response.Presets) == 0 {
		t.Fatalf("got 0 presets, want seeded presets")
	}

	if len(response.Custom) != 2 {
		t.Fatalf("got %d custom exercises, want 2: %+v", len(response.Custom), response.Custom)
	}

	if response.Custom[0].Name != "cable fly" || response.Custom[1].Name != "Zottman curl" {
		t.Fatalf("got custom order [%q, %q], want [%q, %q]", response.Custom[0].Name, response.Custom[1].Name, "cable fly", "Zottman curl")
	}
}

func TestCreateCustomExerciseDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	exerciseID := "11111111-1111-4111-8111-111111111111"
	body := `{"name":"Cable fly", "id":"` + exerciseID + `"}`

	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/custom-exercises", strings.NewReader(body))
	app.createCustomExercise(rec1, req1)

	if rec1.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d (body: %s)", rec1.Code, http.StatusCreated, rec1.Body.String())
	}

	var custom CustomExercise
	if err := json.NewDecoder(rec1.Body).Decode(&custom); err != nil {
		t.Fatalf("decode custom response: %v", err)
	}

	if custom.ID != exerciseID || custom.Name != "Cable fly" || custom.Revision != 1 {
		t.Fatalf(
			"created = (%s, %q, rev %d), want (%s, %q, rev 1)",
			custom.ID, custom.Name, custom.Revision,
			exerciseID, "Cable fly",
		)
	}
	body2 := `{"name":"  Cable fly", "id":"` + exerciseID + `"}`
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/custom-exercises", strings.NewReader(body2))
	app.createCustomExercise(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("first status = %d, want %d (body: %s)", rec2.Code, http.StatusOK, rec2.Body.String())
	}

	var retry CustomExercise
	if err := json.NewDecoder(rec2.Body).Decode(&retry); err != nil {
		t.Fatalf("decode custom response: %v", err)
	}

	if retry.ID != custom.ID || retry.Name != custom.Name || retry.Revision != custom.Revision {
		t.Fatalf("retried = (%s, %q, rev %d), want (%s, %q, rev %d)",
			retry.ID, retry.Name, retry.Revision,
			custom.ID, custom.Name, custom.Revision,
		)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var exerciseCount, opCount, eventCount int
	var lastSequence int64

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM custom_exercises").Scan(&exerciseCount); err != nil {
		t.Fatalf("count custom_exercises: %v", err)
	}

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM processed_operations").Scan(&opCount); err != nil {
		t.Fatalf("count processed_operations: %v", err)
	}

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}

	if err := pool.QueryRow(ctx, "SELECT last_sequence FROM user_change_counters WHERE user_id = $1", "local-dev").Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}

	if exerciseCount != 1 || opCount != 1 || eventCount != 1 || lastSequence != 1 {
		t.Fatalf("got exercises=%d ops=%d events=%d last_sequence=%d, want 1, 1, 1, 1",
			exerciseCount, opCount, eventCount, lastSequence,
		)
	}

	body3 := `{"name":"Incline fly", "id":"` + exerciseID + `"}`

	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/custom-exercises", strings.NewReader(body3))
	app.createCustomExercise(rec3, req3)

	if rec3.Code != http.StatusConflict {
		t.Fatalf("payload conflict status = %d, want %d (body: %s)", rec3.Code, http.StatusConflict, rec3.Body.String())
	}

	wantIDConflict := "Exercise ID conflicts with this request\n"
	if rec3.Body.String() != wantIDConflict {
		t.Fatalf("payload conflict body = %q, want %q", rec3.Body.String(), wantIDConflict)
	}

	body4 := `{"name":"  cable FLY  "}`

	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodPost, "/api/custom-exercises", strings.NewReader(body4))
	app.createCustomExercise(rec4, req4)

	if rec4.Code != http.StatusConflict {
		t.Fatalf("duplicate name conflict status = %d, want %d (body: %s)", rec4.Code, http.StatusConflict, rec4.Body.String())
	}
	wantExerciseConflict := "An active custom exercise with this name already exists\n"
	if rec4.Body.String() != wantExerciseConflict {
		t.Fatalf("duplicate name conflict body = %q, want %q", rec4.Body.String(), wantExerciseConflict)
	}

	otherID := "66666666-6666-4666-8666-666666666666"
	if _, err := pool.Exec(ctx,
		`INSERT INTO custom_exercises (id, user_id, name) VALUES ($1, $2, $3)`,
		otherID, "other-user", "Private curl",
	); err != nil {
		t.Fatalf("insert other user's custom exercise: %v", err)
	}

	otherBody := `{"id":"` + otherID + `","name":"Private curl"}`
	rec5 := httptest.NewRecorder()
	req5 := httptest.NewRequest(http.MethodPost, "/api/custom-exercises", strings.NewReader(otherBody))
	app.createCustomExercise(rec5, req5)

	if rec5.Code != http.StatusConflict {
		t.Fatalf("ownership conflict status = %d, want %d (body: %s)", rec5.Code, http.StatusConflict, rec5.Body.String())
	}
	if rec5.Body.String() != wantIDConflict {
		t.Fatalf("ownership conflict body = %q, want %q", rec5.Body.String(), wantIDConflict)
	}

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM processed_operations").Scan(&opCount); err != nil {
		t.Fatalf("count processed_operations: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT last_sequence FROM user_change_counters WHERE user_id = $1", "local-dev").Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}

	if opCount != 1 || eventCount != 1 || lastSequence != 1 {
		t.Fatalf("after conflicts got ops=%d events=%d last_sequence=%d, want 1, 1, 1", opCount, eventCount, lastSequence)
	}
}

func TestUpdateCustomExerciseDB(t *testing.T) {
	pool := openTestPool(t)
	app := application{pool: pool}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	exerciseID := "11111111-1111-4111-8111-111111111111"
	if _, err := pool.Exec(ctx,
		`INSERT INTO custom_exercises (name, id, user_id)
		VALUES ($1, $2, $3)`, "Cable fly", exerciseID, "local-dev",
	); err != nil {
		t.Fatalf("insert custom exercise: %v", err)
	}
	body1 := `{"name":"  Incline cable fly  ", "expected_revision":1}`
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPut, "/api/custom-exercises/"+exerciseID, strings.NewReader(body1))
	req1.SetPathValue("id", exerciseID)

	app.updateCustomExercise(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d (body: %s)", rec1.Code, http.StatusOK, rec1.Body.String())
	}

	var customExercise CustomExercise
	if err := json.NewDecoder(rec1.Body).Decode(&customExercise); err != nil {
		t.Fatalf("decode custom exercise response: %v", err)
	}

	if customExercise.Name != "Incline cable fly" || customExercise.Revision != 2 || customExercise.ID != exerciseID {
		t.Fatalf("update custom exercise failed, got name %q, revision: %d, id: %q, want %q, %d, %q", customExercise.Name, customExercise.Revision, customExercise.ID, "Incline cable fly", 2, exerciseID)
	}
	var eventCount int
	var lastSequence, eventRevision int64
	var entityType, entityID, operation string

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		"SELECT entity_type, entity_id::text, operation, revision FROM change_log WHERE user_id = $1 AND sequence = 1",
		"local-dev",
	).Scan(&entityType, &entityID, &operation, &eventRevision); err != nil {
		t.Fatalf("read change_log event: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		"SELECT last_sequence FROM user_change_counters WHERE user_id = $1",
		"local-dev",
	).Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}

	if eventCount != 1 || lastSequence != 1 {
		t.Fatalf("got events=%d last_sequence=%d, want 1, 1", eventCount, lastSequence)
	}

	if entityType != "custom_exercise" || entityID != exerciseID || operation != "update" || eventRevision != 2 {
		t.Fatalf(
			"change_log event = (%q, %s, %q, rev %d), want (%q, %s, %q, rev 2)",
			entityType, entityID, operation, eventRevision,
			"custom_exercise", exerciseID, "update",
		)
	}

	body2 := `{"name":"Decline cable fly", "expected_revision":1}`
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPut, "/api/custom-exercises/"+exerciseID, strings.NewReader(body2))
	req2.SetPathValue("id", exerciseID)

	app.updateCustomExercise(rec2, req2)

	if rec2.Code != http.StatusConflict {
		t.Fatalf("update status = %d, want %d (body: %s)", rec2.Code, http.StatusConflict, rec2.Body.String())
	}
	staleBody := "Custom exercise has changed; reload and try again\n"
	if rec2.Body.String() != staleBody {
		t.Fatalf("got body %q, want %q", rec2.Body.String(), staleBody)
	}

	exID := "22222222-2222-4222-8222-222222222222"
	if _, err := pool.Exec(ctx, `INSERT INTO custom_exercises (name, id, user_id)
	VALUES ($1, $2, $3)`, "Cable row", exID, "local-dev"); err != nil {
		t.Fatalf("insert custom exercise: %v", err)
	}

	body3 := `{"name":"  cable ROW  ", "expected_revision":2}`
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPut, "/api/custom-exercises/"+exerciseID, strings.NewReader(body3))
	req3.SetPathValue("id", exerciseID)

	app.updateCustomExercise(rec3, req3)

	if rec3.Code != http.StatusConflict {
		t.Fatalf("update status = %d, want %d (body: %s)", rec3.Code, http.StatusConflict, rec3.Body.String())
	}

	dubBody := "An active custom exercise with this name already exists\n"
	if rec3.Body.String() != dubBody {
		t.Fatalf("got body %q, want %q", rec3.Body.String(), dubBody)
	}

	eID1 := "33333333-3333-4333-8333-333333333333"
	eID2 := "44444444-4444-4444-8444-444444444444"
	eID3 := "55555555-5555-4555-8555-555555555555"

	if _, err := pool.Exec(ctx, `
		INSERT INTO custom_exercises (user_id, id, name, archived_at) VALUES
			('local-dev',$1, 'Zottman curl', now()),
			('other-user',$2, 'deadlift', NULL)
	`, eID1, eID2); err != nil {
		t.Fatalf("seed custom exercises: %v", err)
	}

	renamedBody := `{"name":"Renamed", "expected_revision":1}`
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodPut, "/api/custom-exercises/"+eID1, strings.NewReader(renamedBody))
	req4.SetPathValue("id", eID1)

	app.updateCustomExercise(rec4, req4)

	if rec4.Code != http.StatusNotFound {
		t.Fatalf("update status = %d, want %d (body: %s)", rec4.Code, http.StatusNotFound, rec4.Body.String())
	}

	notFoundBody := "Custom exercise not found\n"
	if rec4.Body.String() != notFoundBody {
		t.Fatalf("got body %q, want %q", rec4.Body.String(), notFoundBody)
	}

	rec5 := httptest.NewRecorder()
	req5 := httptest.NewRequest(http.MethodPut, "/api/custom-exercises/"+eID2, strings.NewReader(renamedBody))
	req5.SetPathValue("id", eID2)

	app.updateCustomExercise(rec5, req5)

	if rec5.Code != http.StatusNotFound {
		t.Fatalf("update status = %d, want %d (body: %s)", rec5.Code, http.StatusNotFound, rec5.Body.String())
	}

	if rec5.Body.String() != notFoundBody {
		t.Fatalf("got body %q, want %q", rec5.Body.String(), notFoundBody)
	}

	rec6 := httptest.NewRecorder()
	req6 := httptest.NewRequest(http.MethodPut, "/api/custom-exercises/"+eID3, strings.NewReader(renamedBody))
	req6.SetPathValue("id", eID3)

	app.updateCustomExercise(rec6, req6)

	if rec6.Code != http.StatusNotFound {
		t.Fatalf("update status = %d, want %d (body: %s)", rec6.Code, http.StatusNotFound, rec6.Body.String())
	}

	if rec6.Body.String() != notFoundBody {
		t.Fatalf("got body %q, want %q", rec6.Body.String(), notFoundBody)
	}

	var oldEx CustomExercise
	if err := pool.QueryRow(ctx, `SELECT name, revision
		FROM custom_exercises WHERE id = $1`, exerciseID).Scan(
		&oldEx.Name,
		&oldEx.Revision,
	); err != nil {
		t.Fatalf("read custom exercises %v", err)
	}

	if oldEx.Name != "Incline cable fly" || oldEx.Revision != 2 {
		t.Fatalf("got name %q and revision %d, wanted %q, %d", oldEx.Name, oldEx.Revision, "Incline cable fly", 2)
	}

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		"SELECT last_sequence FROM user_change_counters WHERE user_id = $1",
		"local-dev",
	).Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}

	if eventCount != 1 || lastSequence != 1 {
		t.Fatalf("got events=%d last_sequence=%d, want 1, 1", eventCount, lastSequence)
	}

}

func TestCreateAndListWorkoutExercisesDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "11111111-1111-4111-8111-111111111111"
	customID := "22222222-2222-4222-8222-222222222222"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (name, id, user_id, started_at)
		VALUES ($1, $2, $3, $4)`, "Push day", workoutID, "local-dev", "2026-12-20T18:00:00Z",
	); err != nil {
		t.Fatalf("insert workout: %v", err)
	}

	if _, err := pool.Exec(ctx,
		`INSERT INTO custom_exercises (name, id, user_id)
		VALUES ($1, $2, $3)`, "Cable fly", customID, "local-dev",
	); err != nil {
		t.Fatalf("insert custom exercise: %v", err)
	}
	var preset PresetExercise
	if err := pool.QueryRow(ctx, `SELECT id::text, name
		FROM preset_exercises
		ORDER BY name
		LIMIT 1`).Scan(
		&preset.ID,
		&preset.Name,
	); err != nil {
		t.Fatalf("read preset exercises %v", err)
	}
	exercisesPath := "/api/workouts/" + workoutID + "/exercises"
	pathValues := map[string]string{"id": workoutID}

	block1ID := "33333333-3333-4333-8333-333333333333"
	body1 := `{"id":"` + block1ID + `", "preset_exercise_id":"` + preset.ID + `"}`
	rec1 := doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, body1, pathValues, http.StatusCreated)
	block1 := decodeBody[WorkoutExercise](t, rec1)

	if block1.ID != block1ID || block1.WorkoutID != workoutID || block1.Position != 1 || block1.Revision != 1 || block1.ExerciseName != preset.Name {
		t.Fatalf(
			"block1 = (id=%s workout=%s pos=%d rev=%d name=%q), want (id=%s workout=%s pos=1 rev=1 name=%q)",
			block1.ID, block1.WorkoutID, block1.Position, block1.Revision, block1.ExerciseName,
			block1ID, workoutID, preset.Name,
		)
	}
	if block1.PresetExerciseID == nil || *block1.PresetExerciseID != preset.ID || block1.CustomExerciseID != nil {
		t.Fatalf("block1 exercise refs = (preset=%v, custom=%v), want (preset=%s, custom=nil)", block1.PresetExerciseID, block1.CustomExerciseID, preset.ID)
	}

	block2ID := "44444444-4444-4444-8444-444444444444"
	body2 := `{"id":"` + block2ID + `", "custom_exercise_id":"` + customID + `"}`
	rec2 := doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, body2, pathValues, http.StatusCreated)
	block2 := decodeBody[WorkoutExercise](t, rec2)

	if block2.ID != block2ID || block2.Position != 2 || block2.Revision != 1 || block2.ExerciseName != "Cable fly" {
		t.Fatalf("block2 = (id=%s pos=%d rev=%d name=%q), want (id=%s pos=2 rev=1 name=%q)",
			block2.ID, block2.Position, block2.Revision, block2.ExerciseName, block2ID, "Cable fly",
		)
	}

	if block2.PresetExerciseID != nil || block2.CustomExerciseID == nil || *block2.CustomExerciseID != customID {
		t.Fatalf("block2 exercise refs = (preset=%v, custom=%v), want (preset=nil, custom=%s)", block2.PresetExerciseID, block2.CustomExerciseID, customID)
	}

	body3 := `{"preset_exercise_id":"` + preset.ID + `"}`

	rec3 := doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, body3, pathValues, http.StatusCreated)
	block3 := decodeBody[WorkoutExercise](t, rec3)

	if block3.ID == "" || block3.ID == block1.ID || block3.Position != 3 || block3.Revision != 1 || block3.ExerciseName != preset.Name {
		t.Fatalf("block3 = (id=%s pos=%d rev=%d name=%q), want (new id != %s pos=3 rev=1 name=%q)",
			block3.ID, block3.Position, block3.Revision, block3.ExerciseName, block1.ID, preset.Name,
		)
	}

	if block3.PresetExerciseID == nil || *block3.PresetExerciseID != preset.ID || block3.CustomExerciseID != nil {
		t.Fatalf("block3 exercise refs = (preset=%v, custom=%v), want (preset=%s, custom=nil)", block3.PresetExerciseID, block3.CustomExerciseID, preset.ID)
	}

	assertUnchanged := func(after string) {
		t.Helper()
		var workoutRevision, lastSequence int64
		var createEvents, operations int
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT revision FROM workouts WHERE id = $1),
			(SELECT last_sequence FROM user_change_counters WHERE user_id = $2),
			(SELECT COUNT(*) FROM change_log WHERE entity_type = 'workout_exercise' AND operation = 'create'),
			(SELECT COUNT(*) FROM processed_operations)`, workoutID, "local-dev",
		).Scan(&workoutRevision, &lastSequence, &createEvents, &operations); err != nil {
			t.Fatalf("read counters after %s: %v", after, err)
		}
		if workoutRevision != 4 || lastSequence != 3 || createEvents != 3 || operations != 2 {
			t.Fatalf("after %s: workout revision=%d last_sequence=%d create events=%d operations=%d, want 4, 3, 3, 2",
				after, workoutRevision, lastSequence, createEvents, operations)
		}
	}
	assertUnchanged("three creates")

	retryRec := doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, body1, pathValues, http.StatusOK)
	retried := decodeBody[WorkoutExercise](t, retryRec)

	if retried.ID != block1.ID || retried.Position != block1.Position {
		t.Fatalf("retry = (id=%s pos=%d), want (id=%s pos=%d)",
			retried.ID, retried.Position, block1.ID, block1.Position)
	}

	assertUnchanged("idempotent retry")

	conflictBody := `{"id":"` + block1ID + `", "custom_exercise_id":"` + customID + `"}`
	doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, conflictBody, pathValues, http.StatusConflict)
	assertUnchanged("payload conflict")

	otherWorkoutID := "88888888-8888-4888-8888-888888888888"
	otherBlockID := "99999999-9999-4999-8999-999999999999"

	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (name, id, user_id, started_at)
		VALUES ($1, $2, $3, $4)`, "Push day", otherWorkoutID, "other-user", "2026-12-20T18:00:00Z",
	); err != nil {
		t.Fatalf("insert other user's workout: %v", err)
	}

	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		VALUES ($1, $2, $3, $4, $5 )`, otherBlockID, "other-user", otherWorkoutID, preset.ID, 1,
	); err != nil {
		t.Fatalf("insert other user's block: %v", err)
	}

	otherReqBody := `{"id":"` + otherBlockID + `", "preset_exercise_id":"` + preset.ID + `"}`
	doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, otherReqBody, pathValues, http.StatusConflict)
	assertUnchanged("ownership conflict")

	archivedID := "66666666-6666-4666-8666-666666666666"
	otherUserID := "77777777-7777-4777-8777-777777777777"
	if _, err := pool.Exec(ctx,
		`INSERT INTO custom_exercises (id, user_id, name, archived_at)
		VALUES ($1, 'local-dev', 'Archived fly', now()), ($2, 'other-user', 'Other fly', NULL)`,
		archivedID, otherUserID,
	); err != nil {
		t.Fatalf("insert unavailable exercises: %v", err)
	}
	for name, exerciseID := range map[string]string{
		"archived exercise":   archivedID,
		"other user exercise": otherUserID,
	} {
		body := `{"custom_exercise_id":"` + exerciseID + `"}`
		doJSON(t, app.createWorkoutExercise, http.MethodPost, exercisesPath, body, pathValues, http.StatusNotFound)
		assertUnchanged(name)
	}

	doJSON(t, app.updateCustomExercise, http.MethodPut, "/api/custom-exercises/"+customID,
		`{"name":"Incline cable fly","expected_revision":1}`, map[string]string{"id": customID}, http.StatusOK)

	listRec := doJSON(t, app.listWorkoutExercises, http.MethodGet, exercisesPath, "", pathValues, http.StatusOK)
	blocks := decodeBody[[]WorkoutExercise](t, listRec)

	wantIDs := []string{block1.ID, block2.ID, block3.ID}
	wantNames := []string{preset.Name, "Incline cable fly", preset.Name}
	if len(blocks) != len(wantIDs) {
		t.Fatalf("listed %d blocks, want %d", len(blocks), len(wantIDs))
	}
	for i, block := range blocks {
		if block.ID != wantIDs[i] || block.ExerciseName != wantNames[i] || block.Position != i+1 {
			t.Fatalf("blocks[%d] = (id=%s name=%q pos=%d), want (id=%s name=%q pos=%d)",
				i, block.ID, block.ExerciseName, block.Position, wantIDs[i], wantNames[i], i+1)
		}
	}
}

func TestReorderWorkoutExercisesDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "11111111-1111-4111-8111-111111111111"
	otherWorkoutID := "22222222-2222-4222-8222-222222222222"
	blockA := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	blockB := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	blockC := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	otherBlock := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (id, user_id, name, started_at)
		VALUES ($1, 'local-dev', 'Push day', now()), ($2, 'other-user', 'Private', now())`,
		workoutID, otherWorkoutID,
	); err != nil {
		t.Fatalf("insert workouts: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		SELECT b.id, b.user_id, b.workout_id, (SELECT id FROM preset_exercises ORDER BY name LIMIT 1), b.position
		FROM (VALUES
			($1::uuid, 'local-dev', $5::uuid, 1),
			($2::uuid, 'local-dev', $5::uuid, 2),
			($3::uuid, 'local-dev', $5::uuid, 3),
			($4::uuid, 'other-user', $6::uuid, 1)
		) AS b (id, user_id, workout_id, position)`,
		blockA, blockB, blockC, otherBlock, workoutID, otherWorkoutID,
	); err != nil {
		t.Fatalf("insert workout exercises: %v", err)
	}

	reorder := func(id string, revision int64, blockIDs []string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(ReorderWorkoutExercisesRequest{ExerciseIDs: blockIDs, ExpectedRevision: revision})
		if err != nil {
			t.Fatalf("encode reorder request: %v", err)
		}
		return doJSON(t, app.reorderWorkoutExercises, http.MethodPut, "/api/workouts/"+id+"/exercises/order",
			string(body), map[string]string{"id": id}, wantStatus)
	}

	// Every block moves to a new position, so each block revision goes from 1 to 2.
	newOrder := []string{blockC, blockA, blockB}

	assertReorderedOnce := func(after string) {
		t.Helper()
		var workoutRevision, lastSequence int64
		var reorderEvents int
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT revision FROM workouts WHERE id = $1),
			(SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev'),
			(SELECT COUNT(*) FROM change_log WHERE entity_type = 'workout' AND operation = 'reorder')`, workoutID,
		).Scan(&workoutRevision, &lastSequence, &reorderEvents); err != nil {
			t.Fatalf("read counters after %s: %v", after, err)
		}
		if workoutRevision != 2 || lastSequence != 1 || reorderEvents != 1 {
			t.Fatalf("after %s: workout revision=%d last_sequence=%d reorder events=%d, want 2, 1, 1",
				after, workoutRevision, lastSequence, reorderEvents)
		}

		listRec := doJSON(t, app.listWorkoutExercises, http.MethodGet, "/api/workouts/"+workoutID+"/exercises",
			"", map[string]string{"id": workoutID}, http.StatusOK)
		blocks := decodeBody[[]WorkoutExercise](t, listRec)
		if len(blocks) != len(newOrder) {
			t.Fatalf("after %s: listed %d blocks, want %d", after, len(blocks), len(newOrder))
		}
		for i, block := range blocks {
			if block.ID != newOrder[i] || block.Position != i+1 || block.Revision != 2 {
				t.Fatalf("after %s: blocks[%d] = (id=%s pos=%d rev=%d), want (id=%s pos=%d rev=2)",
					after, i, block.ID, block.Position, block.Revision, newOrder[i], i+1)
			}
		}
	}

	response := decodeBody[ReorderWorkoutExercisesResponse](t, reorder(workoutID, 1, newOrder, http.StatusOK))
	if response.WorkoutRevision != 2 || len(response.Exercises) != 3 {
		t.Fatalf("response = (revision=%d exercises=%d), want (2, 3)", response.WorkoutRevision, len(response.Exercises))
	}
	assertReorderedOnce("reorder")

	rejected := []struct {
		name       string
		workoutID  string
		revision   int64
		blockIDs   []string
		wantStatus int
	}{
		{"stale revision", workoutID, 1, []string{blockA, blockB, blockC}, http.StatusConflict},
		{"missing block", workoutID, 2, []string{blockA, blockB}, http.StatusBadRequest},
		{"extra block from other user", workoutID, 2, []string{blockA, blockB, blockC, otherBlock}, http.StatusBadRequest},
		{"other user's workout", otherWorkoutID, 1, []string{otherBlock}, http.StatusNotFound},
	}
	for _, tc := range rejected {
		reorder(tc.workoutID, tc.revision, tc.blockIDs, tc.wantStatus)
		assertReorderedOnce(tc.name)
	}
}

func TestDeleteWorkoutExerciseDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	seedWorkoutSets(t, ctx, pool)
	keptBlockID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	addedSetID := "66666666-6666-4666-8666-666666666666"

	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		VALUES ($1, 'local-dev', $2, (SELECT id FROM preset_exercises ORDER BY name LIMIT 1), 2)
	`, keptBlockID, testWorkoutID); err != nil {
		t.Fatalf("insert kept block: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_sets (user_id, workout_exercise_id, position)
		VALUES ('local-dev', $1, 1)
	`, keptBlockID); err != nil {
		t.Fatalf("insert kept set: %v", err)
	}
	// Different starting revisions show whether the block and workout revisions get mixed up.
	if _, err := pool.Exec(ctx, `UPDATE workout_exercises SET revision = 8 WHERE id = $1`, testBlockID); err != nil {
		t.Fatalf("set block revision: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET revision = 4 WHERE id = $1`, testWorkoutID); err != nil {
		t.Fatalf("set workout revision: %v", err)
	}

	remove := func(workoutID, blockID string, revision, wantStatus int) {
		t.Helper()
		doJSON(t, app.deleteWorkoutExercise, http.MethodDelete,
			fmt.Sprintf("/api/workouts/%s/exercises/%s?expected_revision=%d", workoutID, blockID, revision),
			"", map[string]string{"id": workoutID, "exerciseID": blockID}, wantStatus)
	}

	type state struct {
		blocks, sets, deleteEvents    int
		workoutRevision, lastSequence int64
	}
	assertState := func(after string, want state) {
		t.Helper()
		var got state
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT COUNT(*) FROM workout_exercises),
			(SELECT COUNT(*) FROM workout_sets),
			(SELECT COUNT(*) FROM change_log WHERE operation = 'delete'),
			(SELECT revision FROM workouts WHERE id = $1),
			(SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev')`, testWorkoutID,
		).Scan(&got.blocks, &got.sets, &got.deleteEvents, &got.workoutRevision, &got.lastSequence); err != nil {
			t.Fatalf("read state after %s: %v", after, err)
		}
		if got != want {
			t.Fatalf("after %s: state = %+v, want %+v", after, got, want)
		}
	}

	assertEvent := func(sequence, wantRevision, wantWorkoutRevision int64, wantSetIDs string) {
		t.Helper()
		var revision, workoutRevision int64
		var setIDsMatch bool
		if err := pool.QueryRow(ctx, `
			SELECT revision, (payload->>'workout_revision')::bigint,
				payload->'set_ids' @> $2::text::jsonb AND payload->'set_ids' <@ $2::text::jsonb
			FROM change_log
			WHERE user_id = 'local-dev' AND sequence = $1
				AND entity_type = 'workout_exercise' AND operation = 'delete'
		`, sequence, wantSetIDs).Scan(&revision, &workoutRevision, &setIDsMatch); err != nil {
			t.Fatalf("read delete event %d: %v", sequence, err)
		}
		if revision != wantRevision || workoutRevision != wantWorkoutRevision || !setIDsMatch {
			t.Fatalf("event %d: revision=%d workout revision=%d set IDs match=%t, want %d, %d, true",
				sequence, revision, workoutRevision, setIDsMatch, wantRevision, wantWorkoutRevision)
		}
	}

	// Another tab adds a set, which moves the block from revision 8 to 9.
	doJSON(t, app.createWorkoutSet, http.MethodPost, "/api/workouts/"+testWorkoutID+"/sets",
		fmt.Sprintf(`{"id":%q,"workout_exercise_id":%q,"reps":5,"weight_kg":50}`, addedSetID, testBlockID),
		map[string]string{"id": testWorkoutID}, http.StatusCreated)
	unchanged := state{blocks: 3, sets: 4, deleteEvents: 0, workoutRevision: 4, lastSequence: 1}

	rejected := []struct {
		name, workoutID, blockID string
		revision, wantStatus     int
	}{
		{"set added since review", testWorkoutID, testBlockID, 8, http.StatusConflict},
		{"other user's block", testOtherWorkoutID, testOtherBlockID, 1, http.StatusNotFound},
		{"other user's block through own workout", testWorkoutID, testOtherBlockID, 1, http.StatusNotFound},
		{"own block through wrong workout", testSecondWorkoutID, testBlockID, 9, http.StatusNotFound},
	}
	for _, tc := range rejected {
		remove(tc.workoutID, tc.blockID, tc.revision, tc.wantStatus)
		assertState(tc.name, unchanged)
	}

	// An event already using sequence 2 makes the handler's change-log insert fail.
	if _, err := pool.Exec(ctx, `INSERT INTO change_log
		(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ('local-dev', 2, 'workout', $1, 'create', 1, '{}')`, testWorkoutID); err != nil {
		t.Fatalf("insert blocking event: %v", err)
	}
	remove(testWorkoutID, testBlockID, 9, http.StatusInternalServerError)
	assertState("failed event insert", unchanged)
	if _, err := pool.Exec(ctx, `DELETE FROM change_log WHERE sequence = 2`); err != nil {
		t.Fatalf("remove blocking event: %v", err)
	}

	remove(testWorkoutID, testBlockID, 9, http.StatusNoContent)
	deleted := state{blocks: 2, sets: 2, deleteEvents: 1, workoutRevision: 5, lastSequence: 2}
	assertState("delete", deleted)
	assertEvent(2, 10, 5, fmt.Sprintf(`[%q, %q]`, testSetID, addedSetID))

	remove(testWorkoutID, testBlockID, 9, http.StatusNotFound)
	assertState("repeated delete", deleted)

	// An empty block can be deleted, and retrying its create must not bring it back.
	var presetID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM preset_exercises ORDER BY name LIMIT 1`).Scan(&presetID); err != nil {
		t.Fatalf("load preset exercise: %v", err)
	}
	emptyBlockID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	create := func(wantStatus int) {
		t.Helper()
		doJSON(t, app.createWorkoutExercise, http.MethodPost, "/api/workouts/"+testWorkoutID+"/exercises",
			fmt.Sprintf(`{"id":%q,"preset_exercise_id":%q}`, emptyBlockID, presetID),
			map[string]string{"id": testWorkoutID}, wantStatus)
	}
	create(http.StatusCreated)
	remove(testWorkoutID, emptyBlockID, 1, http.StatusNoContent)
	assertEvent(4, 2, 7, `[]`)
	create(http.StatusGone)
	assertState("create retry after delete", state{blocks: 2, sets: 2, deleteEvents: 2, workoutRevision: 7, lastSequence: 4})
}

func TestDeleteWorkoutDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Seeded: a workout with one block and set, an empty workout, and another user's workout.
	seedWorkoutSets(t, ctx, pool)
	secondBlockID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	secondSetID := "66666666-6666-4666-8666-666666666666"
	keptBlockID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"

	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		SELECT b.id, 'local-dev', b.workout_id, (SELECT id FROM preset_exercises ORDER BY name LIMIT 1), b.position
		FROM (VALUES ($1::uuid, $3::uuid, 2), ($2::uuid, $4::uuid, 1)) AS b (id, workout_id, position)
	`, secondBlockID, keptBlockID, testWorkoutID, testSecondWorkoutID); err != nil {
		t.Fatalf("insert blocks: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_sets (id, user_id, workout_exercise_id, position)
		VALUES ($1, 'local-dev', $2, 1), (gen_random_uuid(), 'local-dev', $3, 1)
	`, secondSetID, secondBlockID, keptBlockID); err != nil {
		t.Fatalf("insert sets: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET revision = 5 WHERE id = $1`, testWorkoutID); err != nil {
		t.Fatalf("set workout revision: %v", err)
	}

	remove := func(workoutID string, revision, wantStatus int) {
		t.Helper()
		doJSON(t, app.deleteWorkout, http.MethodDelete,
			fmt.Sprintf("/api/workouts/%s?expected_revision=%d", workoutID, revision),
			"", map[string]string{"id": workoutID}, wantStatus)
	}

	type state struct {
		workouts, blocks, sets, deleteEvents int
		lastSequence                         int64
	}
	assertState := func(after string, want state) {
		t.Helper()
		var got state
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT COUNT(*) FROM workouts),
			(SELECT COUNT(*) FROM workout_exercises),
			(SELECT COUNT(*) FROM workout_sets),
			(SELECT COUNT(*) FROM change_log WHERE operation = 'delete'),
			COALESCE((SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev'), 0)`,
		).Scan(&got.workouts, &got.blocks, &got.sets, &got.deleteEvents, &got.lastSequence); err != nil {
			t.Fatalf("read state after %s: %v", after, err)
		}
		if got != want {
			t.Fatalf("after %s: state = %+v, want %+v", after, got, want)
		}
	}

	unchanged := state{workouts: 3, blocks: 4, sets: 4}
	remove(testWorkoutID, 4, http.StatusConflict)
	assertState("stale revision", unchanged)
	remove(testOtherWorkoutID, 1, http.StatusNotFound)
	assertState("other user's workout", unchanged)

	// An event already using sequence 1 makes the handler's change-log insert fail.
	if _, err := pool.Exec(ctx, `INSERT INTO user_change_counters (user_id, last_sequence) VALUES ('local-dev', 0)`); err != nil {
		t.Fatalf("insert counter: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO change_log
		(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ('local-dev', 1, 'workout', $1, 'create', 1, '{}')`, testWorkoutID); err != nil {
		t.Fatalf("insert blocking event: %v", err)
	}
	remove(testWorkoutID, 5, http.StatusInternalServerError)
	assertState("failed event insert", unchanged)
	if _, err := pool.Exec(ctx, `DELETE FROM change_log`); err != nil {
		t.Fatalf("remove blocking event: %v", err)
	}

	remove(testWorkoutID, 5, http.StatusNoContent)
	deleted := state{workouts: 2, blocks: 2, sets: 2, deleteEvents: 1, lastSequence: 1}
	assertState("delete", deleted)

	var revision int64
	var payload struct {
		ID          string   `json:"id"`
		ExerciseIDs []string `json:"exercise_ids"`
		SetIDs      []string `json:"set_ids"`
	}
	if err := pool.QueryRow(ctx, `
		SELECT revision, payload
		FROM change_log
		WHERE user_id = 'local-dev' AND sequence = 1 AND entity_type = 'workout' AND entity_id = $1
	`, testWorkoutID).Scan(&revision, &payload); err != nil {
		t.Fatalf("read delete event: %v", err)
	}
	slices.Sort(payload.ExerciseIDs)
	slices.Sort(payload.SetIDs)
	if revision != 6 || payload.ID != testWorkoutID ||
		!slices.Equal(payload.ExerciseIDs, []string{testBlockID, secondBlockID}) ||
		!slices.Equal(payload.SetIDs, []string{testSetID, secondSetID}) {
		t.Fatalf("delete event revision=%d payload=%+v, want revision 6 with both blocks and sets", revision, payload)
	}

	remove(testWorkoutID, 5, http.StatusNotFound)
	assertState("repeated delete", deleted)

	// Retrying the original create must not bring a deleted workout back.
	newWorkoutID := "77777777-7777-4777-8777-777777777777"
	create := func(wantStatus int) {
		t.Helper()
		doJSON(t, app.createWorkout, http.MethodPost, "/api/workouts",
			fmt.Sprintf(`{"id":%q,"name":"Leg day","started_at":"2026-12-29T18:00:00Z"}`, newWorkoutID), nil, wantStatus)
	}
	create(http.StatusCreated)
	remove(newWorkoutID, 1, http.StatusNoContent)
	create(http.StatusGone)
	assertState("create retry after delete", state{workouts: 2, blocks: 2, sets: 2, deleteEvents: 2, lastSequence: 3})
}

func TestListWorkoutSetsDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "11111111-1111-4111-8111-111111111111"
	secondWorkoutID := "22222222-2222-4222-8222-222222222222"
	otherWorkoutID := "33333333-3333-4333-8333-333333333333"
	// Bench comes first by position even though its ID sorts last.
	benchID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	flyID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	secondBlockID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	otherBlockID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (id, user_id, name, started_at)
		VALUES ($1, 'local-dev', 'Push day', now()),
			($2, 'local-dev', 'Pull day', now()),
			($3, 'other-user', 'Private', now())`,
		workoutID, secondWorkoutID, otherWorkoutID,
	); err != nil {
		t.Fatalf("insert workouts: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		SELECT b.id, b.user_id, b.workout_id, (SELECT id FROM preset_exercises ORDER BY name LIMIT 1), b.position
		FROM (VALUES
			($1::uuid, 'local-dev', $5::uuid, 1),
			($2::uuid, 'local-dev', $5::uuid, 2),
			($3::uuid, 'local-dev', $6::uuid, 1),
			($4::uuid, 'other-user', $7::uuid, 1)
		) AS b (id, user_id, workout_id, position)`,
		benchID, flyID, secondBlockID, otherBlockID, workoutID, secondWorkoutID, otherWorkoutID,
	); err != nil {
		t.Fatalf("insert workout exercises: %v", err)
	}
	// Inserted out of order, so the query has to sort them. Fly set 2 is not done yet.
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_sets (user_id, workout_exercise_id, position, reps, weight_kg, completed_at)
		VALUES ('local-dev', $2, 2, NULL, NULL, NULL),
			('local-dev', $1, 2, 8, 60, now()),
			('local-dev', $2, 1, 15, 15, now()),
			('local-dev', $1, 1, 10, 60, now()),
			('local-dev', $3, 1, 5, 100, now()),
			('other-user', $4, 1, 5, 100, now())`,
		benchID, flyID, secondBlockID, otherBlockID,
	); err != nil {
		t.Fatalf("insert workout sets: %v", err)
	}

	list := func(id string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		return doJSON(t, app.listWorkoutSets, http.MethodGet, "/api/workouts/"+id+"/sets",
			"", map[string]string{"id": id}, wantStatus)
	}

	sets := decodeBody[[]WorkoutSet](t, list(workoutID, http.StatusOK))
	want := []struct {
		blockID  string
		position int
	}{{benchID, 1}, {benchID, 2}, {flyID, 1}, {flyID, 2}}
	if len(sets) != len(want) {
		t.Fatalf("listed %d sets, want %d", len(sets), len(want))
	}
	for i, set := range sets {
		if set.WorkoutExerciseID != want[i].blockID || set.Position != want[i].position {
			t.Fatalf("sets[%d] = (block=%s pos=%d), want (block=%s pos=%d)",
				i, set.WorkoutExerciseID, set.Position, want[i].blockID, want[i].position)
		}
	}

	if done := sets[0]; done.Reps == nil || *done.Reps != 10 || done.WeightKg == nil || *done.WeightKg != 60 || done.CompletedAt == nil {
		t.Fatalf("completed set = %+v, want 10 reps, 60 kg, and a completion time", done)
	}
	if empty := sets[3]; empty.Reps != nil || empty.WeightKg != nil || empty.CompletedAt != nil {
		t.Fatalf("unfinished set = %+v, want nil reps, weight, and completion time", empty)
	}

	list(otherWorkoutID, http.StatusNotFound)
}

func TestCreateWorkoutSetDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "11111111-1111-4111-8111-111111111111"
	secondWorkoutID := "22222222-2222-4222-8222-222222222222"
	otherWorkoutID := "33333333-3333-4333-8333-333333333333"
	blockID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	otherBlockID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx,
		`INSERT INTO workouts (id, user_id, name, started_at)
		VALUES ($1, 'local-dev', 'Push day', now()),
			($2, 'local-dev', 'Pull day', now()),
			($3, 'other-user', 'Private', now())`,
		workoutID, secondWorkoutID, otherWorkoutID,
	); err != nil {
		t.Fatalf("insert workouts: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_exercises (id, user_id, workout_id, preset_exercise_id, position)
		SELECT b.id, b.user_id, b.workout_id, (SELECT id FROM preset_exercises ORDER BY name LIMIT 1), 1
		FROM (VALUES
			($1::uuid, 'local-dev', $3::uuid),
			($2::uuid, 'other-user', $4::uuid)
		) AS b (id, user_id, workout_id)`,
		blockID, otherBlockID, workoutID, otherWorkoutID,
	); err != nil {
		t.Fatalf("insert workout exercises: %v", err)
	}

	create := func(workoutID, body string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		return doJSON(t, app.createWorkoutSet, http.MethodPost, "/api/workouts/"+workoutID+"/sets",
			body, map[string]string{"id": workoutID}, wantStatus)
	}

	setID := "44444444-4444-4444-8444-444444444444"
	filledBody := `{"id":"` + setID + `","workout_exercise_id":"` + blockID + `","reps":10,"weight_kg":60}`
	filled := decodeBody[WorkoutSet](t, create(workoutID, filledBody, http.StatusCreated))
	if filled.ID != setID || filled.WorkoutExerciseID != blockID || filled.Position != 1 || filled.Revision != 1 ||
		filled.Reps == nil || *filled.Reps != 10 || filled.WeightKg == nil || *filled.WeightKg != 60 || filled.CompletedAt != nil {
		t.Fatalf("filled set = %+v, want position 1, revision 1, 10 reps, 60 kg, not completed", filled)
	}

	blank := decodeBody[WorkoutSet](t, create(workoutID,
		`{"workout_exercise_id":"`+blockID+`"}`, http.StatusCreated))
	if blank.Position != 2 || blank.Reps != nil || blank.WeightKg != nil || blank.CompletedAt != nil {
		t.Fatalf("blank set = %+v, want position 2 with nil reps, weight, and completion time", blank)
	}

	assertTwoCreates := func(after string) {
		t.Helper()
		var blockRevision, lastSequence int64
		var sets, createEvents, operations int
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT revision FROM workout_exercises WHERE id = $1),
			(SELECT last_sequence FROM user_change_counters WHERE user_id = 'local-dev'),
			(SELECT COUNT(*) FROM workout_sets WHERE user_id = 'local-dev'),
			(SELECT COUNT(*) FROM change_log WHERE entity_type = 'workout_set' AND operation = 'create'),
			(SELECT COUNT(*) FROM processed_operations)`, blockID,
		).Scan(&blockRevision, &lastSequence, &sets, &createEvents, &operations); err != nil {
			t.Fatalf("read counters after %s: %v", after, err)
		}
		if blockRevision != 3 || lastSequence != 2 || sets != 2 || createEvents != 2 || operations != 1 {
			t.Fatalf("after %s: block revision=%d last_sequence=%d sets=%d create events=%d operations=%d, want 3, 2, 2, 2, 1",
				after, blockRevision, lastSequence, sets, createEvents, operations)
		}
	}
	assertTwoCreates("two creates")

	retried := decodeBody[WorkoutSet](t, create(workoutID, filledBody, http.StatusOK))
	if retried.ID != filled.ID || retried.Position != filled.Position {
		t.Fatalf("retry = (id=%s pos=%d), want (id=%s pos=%d)", retried.ID, retried.Position, filled.ID, filled.Position)
	}
	assertTwoCreates("idempotent retry")

	create(workoutID, `{"id":"`+setID+`","workout_exercise_id":"`+blockID+`","reps":12,"weight_kg":60}`, http.StatusConflict)
	assertTwoCreates("payload conflict")

	otherSetID := "55555555-5555-4555-8555-555555555555"
	if _, err := pool.Exec(ctx,
		`INSERT INTO workout_sets (id, user_id, workout_exercise_id, position)
		VALUES ($1, 'other-user', $2, 1)`, otherSetID, otherBlockID,
	); err != nil {
		t.Fatalf("insert other user's set: %v", err)
	}
	create(workoutID, `{"id":"`+otherSetID+`","workout_exercise_id":"`+blockID+`"}`, http.StatusConflict)
	assertTwoCreates("ownership conflict")

	rejected := []struct {
		name, workoutID, blockID string
	}{
		{"other user's block", otherWorkoutID, otherBlockID},
		{"other user's block through own workout", workoutID, otherBlockID},
		{"own block through wrong workout", secondWorkoutID, blockID},
	}
	for _, tc := range rejected {
		create(tc.workoutID, `{"workout_exercise_id":"`+tc.blockID+`","reps":5}`, http.StatusNotFound)
		assertTwoCreates(tc.name)
	}
}
