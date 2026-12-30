package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Workout struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	StartedAt time.Time `json:"started_at"`
	CreatedAt time.Time `json:"created_at"`
	Revision  int64     `json:"revision"`
}

type CreateWorkoutRequest struct {
	Name      string    `json:"name"`
	StartedAt time.Time `json:"started_at"`
	ID        *string   `json:"id"`
}

func (app *application) listWorkouts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rows, err := app.pool.Query(ctx, `
		SELECT id::text, user_id, name, started_at, created_at, revision
		FROM workouts
		WHERE user_id = $1
		ORDER BY started_at DESC, id DESC
		`, "local-dev")

	if err != nil {
		log.Printf("query workouts: %v", err)
		http.Error(w, "Could not load workouts", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	workouts := make([]Workout, 0)

	for rows.Next() {
		var workout Workout
		err := rows.Scan(
			&workout.ID,
			&workout.UserID,
			&workout.Name,
			&workout.StartedAt,
			&workout.CreatedAt,
			&workout.Revision,
		)
		if err != nil {
			log.Printf("scan workout: %v", err)
			http.Error(w, "Could not load workouts", http.StatusInternalServerError)
			return
		}

		workout.normalizeTimestamps()

		workouts = append(workouts, workout)
	}

	if err := rows.Err(); err != nil {
		log.Printf("read workouts: %v", err)
		http.Error(w, "Could not load workouts", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(workouts); err != nil {
		log.Printf("failed to write workouts response: %v", err)
	}
}

func (app *application) getWorkout(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	id := r.PathValue("id")
	var workoutID pgtype.UUID
	var workout Workout

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	query := `
	SELECT id::text, user_id, name, started_at, created_at, revision
	FROM workouts
	WHERE user_id = $1 AND id = $2
	`

	err := app.pool.QueryRow(ctx, query, "local-dev", workoutID).Scan(
		&workout.ID,
		&workout.UserID,
		&workout.Name,
		&workout.StartedAt,
		&workout.CreatedAt,
		&workout.Revision,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}

	if err != nil {
		log.Printf("failed to load workout: %v", err)
		http.Error(w, "Could not load workout", http.StatusInternalServerError)
		return
	}

	workout.normalizeTimestamps()

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(workout); err != nil {
		log.Printf("failed to write workout response: %v", err)
	}
}

func (app *application) createWorkout(w http.ResponseWriter, r *http.Request) {
	var request CreateWorkoutRequest
	var extra any
	var workoutID pgtype.UUID

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024*1024))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if err := decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "Request body must contain a single JSON value", http.StatusBadRequest)
		return
	}

	request.Name = strings.TrimSpace(request.Name)
	request.StartedAt = normalizeWorkoutStart(request.StartedAt)

	if request.Name == "" {
		http.Error(w, "Workout name is required", http.StatusBadRequest)
		return
	}

	if request.StartedAt.IsZero() {
		http.Error(w, "Workout start time is required", http.StatusBadRequest)
		return
	}

	if request.ID != nil {
		if err := workoutID.Scan(*request.ID); err != nil {
			http.Error(w, "Invalid workout ID", http.StatusBadRequest)
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf("begin workout transaction: %v", err)
		http.Error(w, "Could not create workout", http.StatusInternalServerError)
		return
	}

	defer tx.Rollback(ctx)

	userID := "local-dev"
	var sequence int64

	query := `INSERT INTO user_change_counters (user_id, last_sequence)
	VALUES ($1, 1)
	ON CONFLICT (user_id)
	DO UPDATE SET last_sequence = user_change_counters.last_sequence + 1
	RETURNING last_sequence`

	if err := tx.QueryRow(ctx, query, userID).Scan(&sequence); err != nil {
		log.Printf("allocate workout change sequence: %v", err)
		http.Error(w, "Could not create workout", http.StatusInternalServerError)
		return
	}

	if workoutID.Valid {
		var wasDeleted bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM change_log
				WHERE user_id = $1 AND entity_type = 'workout' AND entity_id = $2 AND operation = 'delete'
			)
		`, userID, workoutID).Scan(&wasDeleted); err != nil {
			log.Printf("check for deleted workout: %v", err)
			http.Error(w, "Could not create workout", http.StatusInternalServerError)
			return
		}
		if wasDeleted {
			http.Error(w, "Workout was deleted", http.StatusGone)
			return
		}
	}

	var workout Workout
	workoutQuery := `INSERT INTO workouts (user_id, name, started_at, original_name, original_started_at, id)
	VALUES ($1, $2, $3, $2, $3, COALESCE($4::UUID, gen_random_uuid()))
	ON CONFLICT (id) DO NOTHING
	RETURNING id::text, user_id, name, started_at, created_at, revision`

	err = tx.QueryRow(ctx, workoutQuery, userID, request.Name, request.StartedAt, workoutID).Scan(
		&workout.ID,
		&workout.UserID,
		&workout.Name,
		&workout.StartedAt,
		&workout.CreatedAt,
		&workout.Revision,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		var originalName pgtype.Text
		var originalStartedAt pgtype.Timestamptz

		lookupQuery := `SELECT
		    id::text, user_id, name, started_at, created_at, revision,
		    original_name, original_started_at
			FROM workouts
			WHERE user_id = $1 AND id = $2`
		lookupErr := tx.QueryRow(ctx, lookupQuery, userID, workoutID).Scan(
			&workout.ID,
			&workout.UserID,
			&workout.Name,
			&workout.StartedAt,
			&workout.CreatedAt,
			&workout.Revision,
			&originalName,
			&originalStartedAt,
		)
		if lookupErr != nil && !errors.Is(lookupErr, pgx.ErrNoRows) {
			log.Printf("lookup existing workout: %v", lookupErr)
			http.Error(w, "Could not create workout", http.StatusInternalServerError)
			return
		}

		if lookupErr == nil && originalName.Valid &&
			originalStartedAt.Valid && originalName.String == request.Name &&
			originalStartedAt.Time.Equal(request.StartedAt) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			workout.normalizeTimestamps()
			if err := json.NewEncoder(w).Encode(workout); err != nil {
				log.Printf("write workout retry response: %v", err)
			}
			return
		}
		http.Error(w, "Workout ID conflicts with this request", http.StatusConflict)
		return
	}

	if err != nil {
		log.Printf("allocate workout: %v", err)
		http.Error(w, "Could not create workout", http.StatusInternalServerError)
		return
	}

	workout.normalizeTimestamps()

	payload, err := json.Marshal(workout)
	if err != nil {
		log.Printf("serialize workout: %v", err)
		http.Error(w, "Could not create workout", http.StatusInternalServerError)
		return
	}

	changeQuery := `INSERT INTO change_log
	(user_id, sequence, entity_type, entity_id, operation, revision, payload)
	VALUES ($1, $2, 'workout', $3, 'create', $4, $5)`

	if _, err := tx.Exec(
		ctx,
		changeQuery,
		userID,
		sequence,
		workout.ID,
		workout.Revision,
		payload,
	); err != nil {
		log.Printf("inserting change log event: %v", err)
		http.Error(w, "Could not create workout", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit database changes: %v", err)
		http.Error(w, "Could not create workout", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(workout); err != nil {
		log.Printf("failed to write workout request response: %v", err)
	}
}

type UpdateWorkoutRequest struct {
	Name             string `json:"name"`
	ExpectedRevision int64  `json:"expected_revision"`
}

func (app *application) updateWorkout(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var workoutID pgtype.UUID
	var request UpdateWorkoutRequest
	var extra any

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024*1024))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if err := decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "Request body must contain a single JSON value", http.StatusBadRequest)
		return
	}

	request.Name = strings.TrimSpace(request.Name)

	if request.Name == "" {
		http.Error(w, "Workout name is required", http.StatusBadRequest)
		return
	}

	if request.ExpectedRevision <= 0 {
		http.Error(w, "expected revision must be greater than 0", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf(`begin update workout transaction: %v`, err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	defer tx.Rollback(ctx)

	userID := "local-dev"
	var sequence int64

	counterQuery := `INSERT INTO user_change_counters (user_id, last_sequence)
	VALUES ($1, 1)
	ON CONFLICT (user_id)
	DO UPDATE SET last_sequence = user_change_counters.last_sequence + 1
	RETURNING last_sequence`

	if err := tx.QueryRow(ctx, counterQuery, userID).Scan(&sequence); err != nil {
		log.Printf("allocate workout change sequence: %v", err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	var currentRevision int64
	selectQuery := `SELECT revision
	FROM workouts
	WHERE user_id = $1 AND id = $2
	FOR UPDATE`

	err = tx.QueryRow(ctx, selectQuery, userID, workoutID).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("load workout for update: %v", err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	if currentRevision != request.ExpectedRevision {
		http.Error(w, "Workout has changed; reload and try again", http.StatusConflict)
		return
	}

	var workout Workout

	updateQuery := `UPDATE workouts
	SET name = $1, revision = revision + 1
	WHERE user_id = $2 AND id = $3
	RETURNING id::text, user_id, name, started_at, revision, created_at`

	err = tx.QueryRow(ctx, updateQuery, request.Name, userID, workoutID).Scan(
		&workout.ID,
		&workout.UserID,
		&workout.Name,
		&workout.StartedAt,
		&workout.Revision,
		&workout.CreatedAt,
	)
	if err != nil {
		log.Printf("update workout: %v", err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	workout.normalizeTimestamps()

	payload, err := json.Marshal(workout)

	if err != nil {
		log.Printf("serialize workout: %v", err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	changeQuery := `INSERT INTO change_log
	(user_id, sequence, entity_type, entity_id, operation, revision, payload)
	VALUES ($1, $2, 'workout', $3, 'update', $4, $5)`

	_, err = tx.Exec(ctx, changeQuery, userID, sequence, workout.ID, workout.Revision, payload)
	if err != nil {
		log.Printf("inserting change log event: %v", err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit workout update transaction failed: %v", err)
		http.Error(w, "Could not update workout", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(workout); err != nil {
		log.Printf("write workout update response: %v", err)
	}
}

func (app *application) deleteWorkout(w http.ResponseWriter, r *http.Request) {
	var workoutID pgtype.UUID
	if err := workoutID.Scan(r.PathValue("id")); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	expectedRevision, err := strconv.ParseInt(r.URL.Query().Get("expected_revision"), 10, 64)
	if err != nil || expectedRevision <= 0 {
		http.Error(w, "expected revision must be greater than zero", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)
	if err != nil {
		log.Printf("begin workout delete transaction: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	defer tx.Rollback(ctx)

	userID := "local-dev"
	var sequence int64

	if err := tx.QueryRow(ctx, `
		INSERT INTO user_change_counters (user_id, last_sequence)
		VALUES ($1, 1)
		ON CONFLICT (user_id)
		DO UPDATE SET last_sequence = user_change_counters.last_sequence + 1
		RETURNING last_sequence
	`, userID).Scan(&sequence); err != nil {
		log.Printf("allocate workout delete sequence: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	var currentRevision int64
	err = tx.QueryRow(ctx, `
		SELECT revision
		FROM workouts
		WHERE user_id = $1 AND id = $2
		FOR UPDATE
	`, userID, workoutID).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("lock workout for delete: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	if currentRevision != expectedRevision {
		http.Error(w, "Workout has changed; reload and try again", http.StatusConflict)
		return
	}

	rows, err := tx.Query(ctx, `
		DELETE FROM workout_sets
		WHERE user_id = $1
			AND workout_exercise_id IN (
				SELECT id
				FROM workout_exercises
				WHERE user_id = $1 AND workout_id = $2
			)
		RETURNING id::text
	`, userID, workoutID)
	if err != nil {
		log.Printf("delete sets of workout: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}
	setIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		log.Printf("collect deleted set IDs: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	rows, err = tx.Query(ctx, `
		DELETE FROM workout_exercises
		WHERE user_id = $1 AND workout_id = $2
		RETURNING id::text
	`, userID, workoutID)
	if err != nil {
		log.Printf("delete exercises of workout: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}
	exerciseIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		log.Printf("collect deleted exercise IDs: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM workouts
		WHERE user_id = $1 AND id = $2
	`, userID, workoutID); err != nil {
		log.Printf("delete workout: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	payload, err := json.Marshal(map[string]any{
		"id":           workoutID.String(),
		"exercise_ids": exerciseIDs,
		"set_ids":      setIDs,
	})
	if err != nil {
		log.Printf("serialize workout delete event: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO change_log
			(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ($1, $2, 'workout', $3, 'delete', $4, $5)
	`, userID, sequence, workoutID, currentRevision+1, payload); err != nil {
		log.Printf("insert workout delete event: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit workout delete transaction: %v", err)
		http.Error(w, "Could not delete workout", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func normalizeWorkoutStart(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

func (w *Workout) normalizeTimestamps() {
	w.StartedAt = w.StartedAt.UTC()
	w.CreatedAt = w.CreatedAt.UTC()
}
