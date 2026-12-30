package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type WorkoutSet struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	WorkoutExerciseID string     `json:"workout_exercise_id"`
	Position          int        `json:"position"`
	Reps              *int       `json:"reps"`
	WeightKg          *float64   `json:"weight_kg"`
	CompletedAt       *time.Time `json:"completed_at"`
	CreatedAt         time.Time  `json:"created_at"`
	Revision          int64      `json:"revision"`
}

type CreateWorkoutSetRequest struct {
	ID                *string  `json:"id"`
	WorkoutExerciseID string   `json:"workout_exercise_id"`
	Reps              *int     `json:"reps"`
	WeightKg          *float64 `json:"weight_kg"`
}
type CreateWorkoutSetHashInput struct {
	Operation         string   `json:"operation"`
	WorkoutID         string   `json:"workout_id"`
	WorkoutExerciseID string   `json:"workout_exercise_id"`
	Reps              *int     `json:"reps"`
	WeightKg          *float64 `json:"weight_kg"`
}
type UpdateWorkoutSetRequest struct {
	Reps             *int       `json:"reps"`
	WeightKg         *float64   `json:"weight_kg"`
	CompletedAt      *time.Time `json:"completed_at"`
	ExpectedRevision int64      `json:"expected_revision"`
}

func (app *application) listWorkoutSets(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var workoutID pgtype.UUID

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	userID := "local-dev"

	setQuery := `SELECT ws.id::text, ws.user_id, ws.workout_exercise_id::text, ws.position,
		ws.reps, ws.weight_kg, ws.completed_at, ws.created_at, ws.revision
	FROM workout_sets ws
	JOIN workout_exercises we
		ON we.user_id = ws.user_id
		AND we.id = ws.workout_exercise_id
	WHERE ws.user_id = $1 AND we.workout_id = $2
	ORDER BY we.position, we.id, ws.position, ws.id`

	rows, err := app.pool.Query(ctx, setQuery, userID, workoutID)

	if err != nil {
		log.Printf("query workout sets: %v", err)
		http.Error(w, "Could not load workout sets", http.StatusInternalServerError)
		return
	}

	defer rows.Close()

	workoutSets := make([]WorkoutSet, 0)

	for rows.Next() {
		var workoutSet WorkoutSet
		if err := rows.Scan(
			&workoutSet.ID,
			&workoutSet.UserID,
			&workoutSet.WorkoutExerciseID,
			&workoutSet.Position,
			&workoutSet.Reps,
			&workoutSet.WeightKg,
			&workoutSet.CompletedAt,
			&workoutSet.CreatedAt,
			&workoutSet.Revision,
		); err != nil {
			log.Printf("scan workout set: %v", err)
			http.Error(w, "Could not load workout sets", http.StatusInternalServerError)
			return
		}

		workoutSet.normalizeTimestamps()

		workoutSets = append(workoutSets, workoutSet)
	}

	if err := rows.Err(); err != nil {
		log.Printf("read workout sets: %v", err)
		http.Error(w, "Could not load workout sets", http.StatusInternalServerError)
		return
	}

	var workoutExists bool

	query := `SELECT EXISTS (
	SELECT 1
	FROM workouts
	WHERE user_id = $1 AND id = $2
	)`

	err = app.pool.QueryRow(ctx, query, userID, workoutID).Scan(&workoutExists)

	if err != nil {
		log.Printf("check workout for set listing: %v", err)
		http.Error(w, "Could not load workout", http.StatusInternalServerError)
		return
	}

	if !workoutExists {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(workoutSets); err != nil {
		log.Printf("failed to write workout sets response: %v", err)
	}
}

func validateSetValues(reps *int, weightKg *float64) error {
	if reps != nil {
		if *reps <= 0 {
			return errors.New("reps must be greater than zero")
		}
		if *reps > math.MaxInt32 {
			return errors.New("reps must be 2147483647 or less")
		}
	}

	if weightKg != nil {
		if *weightKg < 0 || math.IsNaN(*weightKg) || math.IsInf(*weightKg, 0) {
			return errors.New("weight must be finite and zero or greater")
		}
	}

	return nil
}

func (request *CreateWorkoutSetRequest) validate() error {
	return validateSetValues(request.Reps, request.WeightKg)
}

func (app *application) createWorkoutSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var workoutID pgtype.UUID

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	var request CreateWorkoutSetRequest
	var extra any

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

	var setID, blockID pgtype.UUID
	if request.ID != nil {
		if err := setID.Scan(*request.ID); err != nil {
			http.Error(w, "Invalid workout set ID", http.StatusBadRequest)
			return
		}
	}

	if err := blockID.Scan(request.WorkoutExerciseID); err != nil {
		http.Error(w, "Invalid workout exercise ID", http.StatusBadRequest)
		return
	}

	if err := request.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var requestHash string
	if setID.Valid {
		var err error
		requestHash, err = hashOperationRequest(CreateWorkoutSetHashInput{
			Operation:         "create_workout_set",
			WorkoutID:         workoutID.String(),
			WorkoutExerciseID: blockID.String(),
			Reps:              request.Reps,
			WeightKg:          request.WeightKg,
		})
		if err != nil {
			log.Printf("hash workout set request: %v", err)
			http.Error(w, "Could not create workout set", http.StatusInternalServerError)
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf(`begin workout set transaction: %v`, err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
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
		log.Printf("allocate workout set change sequence: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	if setID.Valid {
		op, found, err := lookupProcessedOperation(ctx, tx, userID, setID)
		if err != nil {
			log.Printf("lookup workout set operation: %v", err)
			http.Error(w, "Could not create workout set", http.StatusInternalServerError)
			return
		}
		if found {
			if op.RequestHash != requestHash || op.EntityType != "workout_set" {
				http.Error(w, "Workout set ID conflicts with this request", http.StatusConflict)
				return
			}

			var existing WorkoutSet
			err := tx.QueryRow(ctx, `
				SELECT id::text, user_id, workout_exercise_id::text, position,
					reps, weight_kg, completed_at, created_at, revision
				FROM workout_sets
				WHERE user_id = $1 AND id = $2
			`, userID, op.EntityID).Scan(
				&existing.ID,
				&existing.UserID,
				&existing.WorkoutExerciseID,
				&existing.Position,
				&existing.Reps,
				&existing.WeightKg,
				&existing.CompletedAt,
				&existing.CreatedAt,
				&existing.Revision,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "Workout set was deleted", http.StatusGone)
				return
			}
			if err != nil {
				log.Printf("load retried workout set: %v", err)
				http.Error(w, "Could not create workout set", http.StatusInternalServerError)
				return
			}
			existing.normalizeTimestamps()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if err := json.NewEncoder(w).Encode(existing); err != nil {
				log.Printf("write workout set retry response: %v", err)
			}
			return
		}
	}

	var blockRevision int64
	err = tx.QueryRow(ctx, `
		SELECT revision
		FROM workout_exercises
		WHERE user_id = $1 AND workout_id = $2 AND id = $3
		FOR UPDATE
	`, userID, workoutID, blockID).Scan(&blockRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout exercise not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("lock workout exercise for set creation: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	var nextPosition int
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(position), 0) + 1
		FROM workout_sets
		WHERE user_id = $1 AND workout_exercise_id = $2
	`, userID, blockID).Scan(&nextPosition)
	if err != nil {
		log.Printf("compute next workout set position: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	var workoutSet WorkoutSet
	err = tx.QueryRow(ctx, `
		INSERT INTO workout_sets (id, user_id, workout_exercise_id, position, reps, weight_kg)
		VALUES (COALESCE($1::uuid, gen_random_uuid()), $2, $3, $4, $5, $6)
		RETURNING id::text, user_id, workout_exercise_id::text, position,
			reps, weight_kg, completed_at, created_at, revision
	`, setID, userID, blockID, nextPosition, request.Reps, request.WeightKg).Scan(
		&workoutSet.ID,
		&workoutSet.UserID,
		&workoutSet.WorkoutExerciseID,
		&workoutSet.Position,
		&workoutSet.Reps,
		&workoutSet.WeightKg,
		&workoutSet.CompletedAt,
		&workoutSet.CreatedAt,
		&workoutSet.Revision,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "workout_sets_pkey" {
			http.Error(w, "Workout set ID conflicts with this request", http.StatusConflict)
			return
		}
		log.Printf("insert workout set: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workout_exercises
		SET revision = revision + 1
		WHERE user_id = $1 AND id = $2
	`, userID, blockID); err != nil {
		log.Printf("bump workout exercise revision for set creation: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	if setID.Valid {
		if err := recordProcessedOperation(ctx, tx, userID, setID, requestHash, "workout_set", workoutSet.ID); err != nil {
			log.Printf("record workout set operation: %v", err)
			http.Error(w, "Could not create workout set", http.StatusInternalServerError)
			return
		}
	}

	workoutSet.normalizeTimestamps()

	payload, err := json.Marshal(workoutSet)

	if err != nil {
		log.Printf("serialize workout set: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	changeQuery := `INSERT INTO change_log
    (user_id, sequence, entity_type, entity_id, operation, revision, payload)
	VALUES ($1, $2, 'workout_set', $3, 'create', $4, $5)`

	if _, err := tx.Exec(
		ctx,
		changeQuery,
		userID,
		sequence,
		workoutSet.ID,
		workoutSet.Revision,
		payload,
	); err != nil {
		log.Printf("insert workout set change event: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit workout set transaction: %v", err)
		http.Error(w, "Could not create workout set", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(workoutSet); err != nil {
		log.Printf("write workout set response: %v", err)
	}
}

func (request *UpdateWorkoutSetRequest) validate() error {
	if err := validateSetValues(request.Reps, request.WeightKg); err != nil {
		return err
	}

	if request.CompletedAt != nil && (request.Reps == nil || request.WeightKg == nil) {
		return errors.New("reps and weight are required to complete a set")
	}

	if request.ExpectedRevision <= 0 {
		return errors.New("expected revision must be greater than zero")
	}

	return nil
}

func (app *application) updateWorkoutSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	setID := r.PathValue("setID")

	var workoutID pgtype.UUID
	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	var workoutSetID pgtype.UUID
	if err := workoutSetID.Scan(setID); err != nil {
		http.Error(w, "Invalid workout set ID", http.StatusBadRequest)
		return
	}

	var request UpdateWorkoutSetRequest
	var extra any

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

	if err := request.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf(`begin workout set transaction: %v`, err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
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
		log.Printf("allocate workout set change sequence: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	var currentRevision int64
	var blockID string
	err = tx.QueryRow(ctx, `
		SELECT ws.revision, ws.workout_exercise_id::text
		FROM workout_sets ws
		JOIN workout_exercises we
			ON we.user_id = ws.user_id
			AND we.id = ws.workout_exercise_id
		WHERE ws.user_id = $1 AND we.workout_id = $2 AND ws.id = $3
		FOR UPDATE
	`, userID, workoutID, workoutSetID).Scan(&currentRevision, &blockID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout set not found", http.StatusNotFound)
		return
	}

	if err != nil {
		log.Printf("failed to load workout set: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	if currentRevision != request.ExpectedRevision {
		http.Error(w, "Workout set has changed; reload and try again", http.StatusConflict)
		return
	}

	var workoutSet WorkoutSet
	err = tx.QueryRow(ctx, `
		UPDATE workout_sets
		SET reps = $1, weight_kg = $2, completed_at = $3, revision = revision + 1
		WHERE user_id = $4 AND id = $5
		RETURNING id::text, user_id, workout_exercise_id::text, position,
			reps, weight_kg, completed_at, created_at, revision
	`, request.Reps, request.WeightKg, request.CompletedAt, userID, workoutSetID).Scan(
		&workoutSet.ID,
		&workoutSet.UserID,
		&workoutSet.WorkoutExerciseID,
		&workoutSet.Position,
		&workoutSet.Reps,
		&workoutSet.WeightKg,
		&workoutSet.CompletedAt,
		&workoutSet.CreatedAt,
		&workoutSet.Revision,
	)
	if err != nil {
		log.Printf("update workout set: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workout_exercises
		SET revision = revision + 1
		WHERE user_id = $1 AND id = $2
	`, userID, blockID); err != nil {
		log.Printf("bump workout exercise revision for set update: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	workoutSet.normalizeTimestamps()

	payload, err := json.Marshal(workoutSet)

	if err != nil {
		log.Printf("serialize workout set: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	changeLogQuery := `INSERT INTO change_log
    (user_id, sequence, entity_type, entity_id, operation, revision, payload)
	VALUES ($1, $2, 'workout_set', $3, 'update', $4, $5)`

	if _, err := tx.Exec(ctx,
		changeLogQuery,
		userID,
		sequence,
		workoutSetID,
		workoutSet.Revision,
		payload,
	); err != nil {
		log.Printf("insert workout set update event: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit workout set update transaction failed: %v", err)
		http.Error(w, "Could not update workout set", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(workoutSet); err != nil {
		log.Printf("write workout set response: %v", err)
	}

}

func (app *application) deleteWorkoutSet(w http.ResponseWriter, r *http.Request) {
	var workoutID pgtype.UUID
	if err := workoutID.Scan(r.PathValue("id")); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	var workoutSetID pgtype.UUID
	if err := workoutSetID.Scan(r.PathValue("setID")); err != nil {
		http.Error(w, "Invalid workout set ID", http.StatusBadRequest)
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
		log.Printf("begin workout set delete transaction: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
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
		log.Printf("allocate workout set delete sequence: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	var currentRevision int64
	var blockID string
	err = tx.QueryRow(ctx, `
		SELECT ws.revision, ws.workout_exercise_id::text
		FROM workout_sets ws
		JOIN workout_exercises we
			ON we.user_id = ws.user_id
			AND we.id = ws.workout_exercise_id
		WHERE ws.user_id = $1 AND we.workout_id = $2 AND ws.id = $3
		FOR UPDATE
	`, userID, workoutID, workoutSetID).Scan(&currentRevision, &blockID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout set not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("load workout set for delete: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	if currentRevision != expectedRevision {
		http.Error(w, "Workout set has changed; reload and try again", http.StatusConflict)
		return
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM workout_sets
		WHERE user_id = $1 AND id = $2
	`, userID, workoutSetID); err != nil {
		log.Printf("delete workout set: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workout_exercises
		SET revision = revision + 1
		WHERE user_id = $1 AND id = $2
	`, userID, blockID); err != nil {
		log.Printf("bump workout exercise revision for set delete: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	payload, err := json.Marshal(map[string]string{
		"id":                  workoutSetID.String(),
		"workout_exercise_id": blockID,
	})
	if err != nil {
		log.Printf("serialize workout set delete event: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO change_log
			(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ($1, $2, 'workout_set', $3, 'delete', $4, $5)
	`, userID, sequence, workoutSetID, currentRevision+1, payload); err != nil {
		log.Printf("insert workout set delete event: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit workout set delete transaction: %v", err)
		http.Error(w, "Could not delete workout set", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (ws *WorkoutSet) normalizeTimestamps() {
	ws.CreatedAt = ws.CreatedAt.UTC()
	if ws.CompletedAt != nil {
		completedAt := ws.CompletedAt.UTC()
		ws.CompletedAt = &completedAt
	}
}
