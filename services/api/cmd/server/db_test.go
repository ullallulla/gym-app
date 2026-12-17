package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestUpdateWorkoutSetConflictDB(t *testing.T) {
	pool := openTestPool(t)
	app := &application{pool: pool}

	workoutID := "44444444-4444-4444-8444-444444444444"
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

	setBody := `{"exercise_name":"Bench press","reps":8,"weight_kg":60}`

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/workouts/"+first.ID+"/sets", strings.NewReader(setBody))
	req2.SetPathValue("id", first.ID)
	app.createWorkoutSet(rec2, req2)

	if rec2.Code != http.StatusCreated {
		t.Fatalf("create set status = %d, want %d (body: %s)", rec2.Code, http.StatusCreated, rec2.Body.String())
	}

	var firstSet WorkoutSet
	if err := json.NewDecoder(rec2.Body).Decode(&firstSet); err != nil {
		t.Fatalf("decode set response: %v", err)
	}

	if firstSet.Revision != 1 {
		t.Fatalf("workoutSet revision =  %d, want rev 1", firstSet.Revision)
	}

	updateBody := `{"exercise_name":"Bench press","reps":10,"weight_kg":62.5,"expected_revision":1}`
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPut, "/api/workouts/"+first.ID+"/sets/"+firstSet.ID, strings.NewReader(updateBody))
	req3.SetPathValue("id", first.ID)
	req3.SetPathValue("setID", firstSet.ID)
	app.updateWorkoutSet(rec3, req3)

	if rec3.Code != http.StatusOK {
		t.Fatalf("update set status = %d, want %d (body: %s)", rec3.Code, http.StatusOK, rec3.Body.String())
	}

	var updatedSet WorkoutSet
	if err := json.NewDecoder(rec3.Body).Decode(&updatedSet); err != nil {
		t.Fatalf("decode set response: %v", err)
	}

	if updatedSet.ExerciseName != "Bench press" || updatedSet.Reps != 10 || updatedSet.WeightKg != 62.5 || updatedSet.Revision != 2 {
		t.Fatalf("updated set = (%q, %d reps, %g kg, rev %d), want (%q, 10 reps, 62.5 kg, rev 2)", updatedSet.ExerciseName, updatedSet.Reps, updatedSet.WeightKg, updatedSet.Revision, "Bench press")
	}

	staleBody := `{"exercise_name":"Incline press","reps":5,"weight_kg":50,"expected_revision":1}`
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodPut, "/api/workouts/"+first.ID+"/sets/"+firstSet.ID, strings.NewReader(staleBody))
	req4.SetPathValue("id", first.ID)
	req4.SetPathValue("setID", firstSet.ID)
	app.updateWorkoutSet(rec4, req4)

	if rec4.Code != http.StatusConflict {
		t.Fatalf("update set status = %d, want %d (body: %s)", rec4.Code, http.StatusConflict, rec4.Body.String())
	}

	wantBody := "Workout set has changed; reload and try again\n"
	if rec4.Body.String() != wantBody {
		t.Fatalf("set conflict body = %q, want %q", rec4.Body.String(), wantBody)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var workoutSet WorkoutSet
	var eventCount, lastSequence int
	if err := pool.QueryRow(ctx, "SELECT exercise_name, reps, weight_kg, revision FROM workout_sets WHERE id = $1", firstSet.ID).Scan(&workoutSet.ExerciseName, &workoutSet.Reps, &workoutSet.WeightKg, &workoutSet.Revision); err != nil {
		t.Fatalf("read workout set: %v", err)
	}

	if err := pool.QueryRow(ctx, "SELECT COUNT(*) from change_log").Scan(&eventCount); err != nil {
		t.Fatalf("count change_log: %v", err)
	}

	if err := pool.QueryRow(ctx, "SELECT last_sequence FROM user_change_counters WHERE user_id = $1", "local-dev").Scan(&lastSequence); err != nil {
		t.Fatalf("read counter: %v", err)
	}

	if workoutSet.ExerciseName != "Bench press" || workoutSet.Reps != 10 || workoutSet.WeightKg != 62.5 || workoutSet.Revision != 2 {
		t.Fatalf("updated set = (%q, %d reps, %g kg, rev %d), want (%q, 10 reps, 62.5 kg, rev 2)", workoutSet.ExerciseName, workoutSet.Reps, workoutSet.WeightKg, workoutSet.Revision, "Bench press")
	}

	if eventCount != 3 || lastSequence != 3 {
		t.Fatalf("change_log count %v, last sequence count %v, want 3, 3", eventCount, lastSequence)
	}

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
