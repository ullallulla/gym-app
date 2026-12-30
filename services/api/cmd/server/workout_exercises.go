package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type WorkoutExercise struct {
	ID               string    `json:"id"`
	UserID           string    `json:"user_id"`
	WorkoutID        string    `json:"workout_id"`
	PresetExerciseID *string   `json:"preset_exercise_id"`
	CustomExerciseID *string   `json:"custom_exercise_id"`
	ExerciseName     string    `json:"exercise_name"`
	Position         int       `json:"position"`
	Revision         int64     `json:"revision"`
	CreatedAt        time.Time `json:"created_at"`
}

type CreateWorkoutExerciseRequest struct {
	ID               *string `json:"id"`
	PresetExerciseID *string `json:"preset_exercise_id"`
	CustomExerciseID *string `json:"custom_exercise_id"`
}

type CreateWorkoutExerciseHashInput struct {
	Operation        string `json:"operation"`
	WorkoutID        string `json:"workout_id"`
	PresetExerciseID string `json:"preset_exercise_id"`
	CustomExerciseID string `json:"custom_exercise_id"`
}

type ReorderWorkoutExercisesRequest struct {
	ExerciseIDs      []string `json:"exercise_ids"`
	ExpectedRevision int64    `json:"expected_revision"`
}

type ReorderedWorkoutExercise struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
	Revision int64  `json:"revision"`
}

type ReorderWorkoutExercisesResponse struct {
	WorkoutID       string                     `json:"workout_id"`
	WorkoutRevision int64                      `json:"workout_revision"`
	Exercises       []ReorderedWorkoutExercise `json:"exercises"`
}

func (app *application) listWorkoutExercises(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var workoutID pgtype.UUID

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	userID := "local-dev"

	weQuery := `SELECT we.id::text, we.user_id, we.workout_id::text, we.preset_exercise_id::text, we.custom_exercise_id::text,
    COALESCE(pe.name, ce.name), we.position, we.revision, we.created_at
	FROM workout_exercises we
	LEFT JOIN preset_exercises pe
    ON pe.id = we.preset_exercise_id
	LEFT JOIN custom_exercises ce
    ON ce.user_id = we.user_id
    AND ce.id = we.custom_exercise_id
	WHERE we.user_id = $1 AND we.workout_id = $2
	ORDER BY we.position, we.id`

	rows, err := app.pool.Query(ctx, weQuery, userID, workoutID)

	if err != nil {
		log.Printf("query workout exercises: %v", err)
		http.Error(w, "Could not load workout exercises", http.StatusInternalServerError)
		return
	}

	defer rows.Close()

	workoutExercises := make([]WorkoutExercise, 0)

	for rows.Next() {
		var workoutExercise WorkoutExercise
		if err := rows.Scan(
			&workoutExercise.ID,
			&workoutExercise.UserID,
			&workoutExercise.WorkoutID,
			&workoutExercise.PresetExerciseID,
			&workoutExercise.CustomExerciseID,
			&workoutExercise.ExerciseName,
			&workoutExercise.Position,
			&workoutExercise.Revision,
			&workoutExercise.CreatedAt,
		); err != nil {
			log.Printf("scan workout exercise: %v", err)
			http.Error(w, "Could not load workout exercise", http.StatusInternalServerError)
			return
		}
		workoutExercise.CreatedAt = workoutExercise.CreatedAt.UTC()

		workoutExercises = append(workoutExercises, workoutExercise)
	}

	if err := rows.Err(); err != nil {
		log.Printf("read workout exercises: %v", err)
		http.Error(w, "Could not load workout exercises", http.StatusInternalServerError)
		return
	}

	var workoutExists bool

	if err := app.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM workouts
		WHERE user_id = $1 AND id = $2)`, userID, workoutID).Scan(&workoutExists); err != nil {
		log.Printf("check workout for exercise listing: %v", err)
		http.Error(w, "Could not load workout exercises", http.StatusInternalServerError)
		return
	}

	if !workoutExists {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(workoutExercises); err != nil {
		log.Printf("failed to write workout exercises response: %v", err)
	}

}

func (app *application) createWorkoutExercise(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var workoutID pgtype.UUID

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	var request CreateWorkoutExerciseRequest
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

	var blockID, presetExerciseID, customExerciseID pgtype.UUID

	if request.ID != nil {
		if err := blockID.Scan(*request.ID); err != nil {
			http.Error(w, "Invalid workout exercise ID", http.StatusBadRequest)
			return
		}
	}

	hasPreset := request.PresetExerciseID != nil
	hasCustom := request.CustomExerciseID != nil
	if hasPreset == hasCustom {
		http.Error(w, "Exactly one of preset_exercise_id or custom_exercise_id is required", http.StatusBadRequest)
		return
	}

	if hasPreset {
		if err := presetExerciseID.Scan(*request.PresetExerciseID); err != nil {
			http.Error(w, "Invalid preset exercise ID", http.StatusBadRequest)
			return
		}
	} else {
		if err := customExerciseID.Scan(*request.CustomExerciseID); err != nil {
			http.Error(w, "Invalid custom exercise ID", http.StatusBadRequest)
			return
		}
	}

	var requestHash string
	if blockID.Valid {
		var err error
		hashInput := CreateWorkoutExerciseHashInput{
			Operation: "create_workout_exercise",
			WorkoutID: workoutID.String(),
		}
		if hasPreset {
			hashInput.PresetExerciseID = presetExerciseID.String()
		} else {
			hashInput.CustomExerciseID = customExerciseID.String()
		}
		requestHash, err = hashOperationRequest(hashInput)
		if err != nil {
			log.Printf("hash workout exercise request: %v", err)
			http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf("begin workout exercise transaction: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	defer tx.Rollback(ctx)

	userID := "local-dev"
	var sequence int64
	seqQuery := `INSERT INTO user_change_counters (user_id, last_sequence)
	VALUES ($1, 1)
	ON CONFLICT (user_id)
	DO UPDATE SET last_sequence = user_change_counters.last_sequence + 1
	RETURNING last_sequence`

	if err := tx.QueryRow(ctx, seqQuery, userID).Scan(&sequence); err != nil {
		log.Printf("allocate exercise change sequence: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	if blockID.Valid {
		op, found, err := lookupProcessedOperation(ctx, tx, userID, blockID)
		if err != nil {
			log.Printf("lookup workout exercise operation: %v", err)
			http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
			return
		}
		if found {
			if op.RequestHash == requestHash && op.EntityType == "workout_exercise" {
				var existing WorkoutExercise
				err := tx.QueryRow(ctx, `
					SELECT we.id::text, we.user_id, we.workout_id::text,
						we.preset_exercise_id::text, we.custom_exercise_id::text,
						COALESCE(pe.name, ce.name), we.position, we.revision, we.created_at
					FROM workout_exercises we
					LEFT JOIN preset_exercises pe
						ON pe.id = we.preset_exercise_id
					LEFT JOIN custom_exercises ce
						ON ce.user_id = we.user_id
						AND ce.id = we.custom_exercise_id
					WHERE we.user_id = $1 AND we.id = $2
				`, userID, op.EntityID).Scan(
					&existing.ID,
					&existing.UserID,
					&existing.WorkoutID,
					&existing.PresetExerciseID,
					&existing.CustomExerciseID,
					&existing.ExerciseName,
					&existing.Position,
					&existing.Revision,
					&existing.CreatedAt,
				)
				if errors.Is(err, pgx.ErrNoRows) {
					http.Error(w, "Workout exercise was deleted", http.StatusGone)
					return
				}
				if err != nil {
					log.Printf("load retried workout exercise: %v", err)
					http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
					return
				}
				existing.CreatedAt = existing.CreatedAt.UTC()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				if err := json.NewEncoder(w).Encode(existing); err != nil {
					log.Printf("write workout exercise retry response: %v", err)
				}
				return
			}
			http.Error(w, "Workout exercise ID conflicts with this request", http.StatusConflict)
			return
		}
	}
	var workoutRevision int64
	err = tx.QueryRow(ctx, `
		SELECT revision
		FROM workouts
		WHERE user_id = $1 AND id = $2
		FOR UPDATE
	`, userID, workoutID).Scan(&workoutRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("lock workout for exercise creation: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	var exerciseName string
	if hasPreset {
		err = tx.QueryRow(ctx, `
			SELECT name
			FROM preset_exercises
			WHERE id = $1
		`, presetExerciseID).Scan(&exerciseName)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT name
			FROM custom_exercises
			WHERE user_id = $1 AND id = $2 AND archived_at IS NULL
		`, userID, customExerciseID).Scan(&exerciseName)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Exercise not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("load exercise for workout block: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	var nextPosition int
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(position), 0) + 1
		FROM workout_exercises
		WHERE user_id = $1 AND workout_id = $2
		`, userID, workoutID).Scan(&nextPosition)
	if err != nil {
		log.Printf("compute next workout exercise position: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	var workoutExercise WorkoutExercise
	insertQuery := `INSERT INTO workout_exercises
			(id, user_id, workout_id, preset_exercise_id, custom_exercise_id, position)
		VALUES (COALESCE($1::uuid, gen_random_uuid()), $2, $3, $4, $5, $6)
		RETURNING id::text, user_id, workout_id::text, preset_exercise_id::text, custom_exercise_id::text, position, revision, created_at`

	err = tx.QueryRow(
		ctx,
		insertQuery,
		blockID,
		userID,
		workoutID,
		presetExerciseID,
		customExerciseID,
		nextPosition,
	).Scan(
		&workoutExercise.ID,
		&workoutExercise.UserID,
		&workoutExercise.WorkoutID,
		&workoutExercise.PresetExerciseID,
		&workoutExercise.CustomExerciseID,
		&workoutExercise.Position,
		&workoutExercise.Revision,
		&workoutExercise.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "workout_exercises_pkey" {
			http.Error(w, "Workout exercise ID conflicts with this request", http.StatusConflict)
			return
		}
		log.Printf("insert workout exercise: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	workoutExercise.ExerciseName = exerciseName
	workoutExercise.CreatedAt = workoutExercise.CreatedAt.UTC()

	updateWorkoutQuery := `UPDATE workouts
	SET revision = $1
	WHERE user_id = $2 AND id = $3`

	if _, err := tx.Exec(ctx, updateWorkoutQuery, workoutRevision+1, userID, workoutID); err != nil {
		log.Printf("bump workout revision for exercise creation: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}
	if blockID.Valid {
		if err := recordProcessedOperation(ctx, tx, userID, blockID, requestHash, "workout_exercise", workoutExercise.ID); err != nil {
			log.Printf("record workout exercise operation: %v", err)
			http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
			return
		}
	}
	payload, err := json.Marshal(workoutExercise)
	if err != nil {
		log.Printf("serialize workout exercise: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}
	changeQuery := `INSERT INTO change_log
		(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ($1, $2, 'workout_exercise', $3, 'create', $4, $5)`

	if _, err := tx.Exec(
		ctx,
		changeQuery,
		userID,
		sequence,
		workoutExercise.ID,
		workoutExercise.Revision,
		payload,
	); err != nil {
		log.Printf("inserting workout exercise change log event: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit database changes: %v", err)
		http.Error(w, "Could not create workout exercise", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(workoutExercise); err != nil {
		log.Printf("failed to write workout exercise request response: %v", err)
	}
}

func (app *application) reorderWorkoutExercises(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var workoutID pgtype.UUID

	if err := workoutID.Scan(id); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	var request ReorderWorkoutExercisesRequest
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

	if request.ExpectedRevision <= 0 {
		http.Error(w, "expected revision must be greater than 0", http.StatusBadRequest)
		return
	}

	if len(request.ExerciseIDs) == 0 {
		http.Error(w, "exercise ids must not be empty", http.StatusBadRequest)
		return
	}

	orderedIDs := make([]pgtype.UUID, 0, len(request.ExerciseIDs))
	seen := make(map[string]struct{}, len(request.ExerciseIDs))

	for _, rawID := range request.ExerciseIDs {
		var blockID pgtype.UUID
		if err := blockID.Scan(rawID); err != nil {
			http.Error(w, "Invalid workout exercise ID", http.StatusBadRequest)
			return
		}

		canonicalID := blockID.String()
		if _, exists := seen[canonicalID]; exists {
			http.Error(w, "Duplicate workout exercise ID", http.StatusBadRequest)
			return
		}
		seen[canonicalID] = struct{}{}
		orderedIDs = append(orderedIDs, blockID)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf("begin workout exercise transaction: %v", err)
		http.Error(w, "Could not reorder workout exercise", http.StatusInternalServerError)
		return
	}

	defer tx.Rollback(ctx)

	userID := "local-dev"
	var sequence int64
	seqQuery := `INSERT INTO user_change_counters (user_id, last_sequence)
	VALUES ($1, 1)
	ON CONFLICT (user_id)
	DO UPDATE SET last_sequence = user_change_counters.last_sequence + 1
	RETURNING last_sequence`

	if err := tx.QueryRow(ctx, seqQuery, userID).Scan(&sequence); err != nil {
		log.Printf("allocate exercise change sequence: %v", err)
		http.Error(w, "Could not reorder workout exercise", http.StatusInternalServerError)
		return
	}

	var currentRevision int64

	err = tx.QueryRow(ctx, `SELECT revision
		FROM workouts
		WHERE user_id = $1 AND id = $2
		FOR UPDATE`, userID, workoutID).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("lock workout for exercise reorder: %v", err)
		http.Error(w, "Could not reorder workout exercise", http.StatusInternalServerError)
		return
	}

	if currentRevision != request.ExpectedRevision {
		http.Error(w, "Workout has changed; reload and try again", http.StatusConflict)
		return
	}

	rows, err := tx.Query(ctx, `
			SELECT id::text
			FROM workout_exercises
			WHERE user_id = $1 AND workout_id = $2
			ORDER BY id
			FOR UPDATE
		`, userID, workoutID)
	if err != nil {
		log.Printf("lock workout exercises for reorder: %v", err)
		http.Error(w, "Could not reorder workout exercises", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	existingCount := 0
	for rows.Next() {
		var existingID string
		if err := rows.Scan(&existingID); err != nil {
			log.Printf("scan workout exercise ID for reorder: %v", err)
			http.Error(w, "Could not reorder workout exercises", http.StatusInternalServerError)
			return
		}
		if _, ok := seen[existingID]; !ok {
			http.Error(w, "exercise_ids must match the workout's current exercises", http.StatusBadRequest)
			return
		}
		existingCount++
	}
	if err := rows.Err(); err != nil {
		log.Printf("read workout exercise IDs for reorder: %v", err)
		http.Error(w, "Could not reorder workout exercises", http.StatusInternalServerError)
		return
	}
	rows.Close()

	if existingCount != len(orderedIDs) {
		http.Error(w, "exercise_ids must match the workout's current exercises", http.StatusBadRequest)
		return
	}

	reordered := make([]ReorderedWorkoutExercise, 0, len(orderedIDs))
	updateBlockQuery := `UPDATE workout_exercises
		SET position = $1, revision = revision + 1
		WHERE user_id = $2 AND workout_id = $3 AND id = $4
		RETURNING id::text, position, revision`

	for i, blockID := range orderedIDs {
		var updated ReorderedWorkoutExercise
		err := tx.QueryRow(ctx, updateBlockQuery, i+1, userID, workoutID, blockID).Scan(
			&updated.ID,
			&updated.Position,
			&updated.Revision,
		)
		if err != nil {
			log.Printf("update workout exercise position: %v", err)
			http.Error(w, "Could not reorder workout exercises", http.StatusInternalServerError)
			return
		}
		reordered = append(reordered, updated)
	}

	newWorkoutRevision := currentRevision + 1

	_, err = tx.Exec(ctx, `UPDATE workouts
		SET revision = $1
		WHERE user_id = $2 AND id = $3`, newWorkoutRevision, userID, workoutID)

	if err != nil {
		log.Printf("bump workout revision for exercise reorder: %v", err)
		http.Error(w, "Could not reorder workout exercises", http.StatusInternalServerError)
		return
	}

	response := ReorderWorkoutExercisesResponse{
		WorkoutID:       workoutID.String(),
		WorkoutRevision: newWorkoutRevision,
		Exercises:       reordered,
	}

	payload, err := json.Marshal(response)
	if err != nil {
		log.Printf("serialize workout exercise: %v", err)
		http.Error(w, "Could not reorder workout exercise", http.StatusInternalServerError)
		return
	}

	changeQuery := `INSERT INTO change_log
		(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ($1, $2, 'workout', $3, 'reorder', $4, $5)`

	if _, err := tx.Exec(
		ctx,
		changeQuery,
		userID,
		sequence,
		response.WorkoutID,
		response.WorkoutRevision,
		payload,
	); err != nil {
		log.Printf("inserting workout change log event: %v", err)
		http.Error(w, "Could not reorder workout exercise", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit database changes: %v", err)
		http.Error(w, "Could not reorder workout exercise", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("failed to write workout request response: %v", err)
	}
}

func (app *application) deleteWorkoutExercise(w http.ResponseWriter, r *http.Request) {
	var workoutID pgtype.UUID
	if err := workoutID.Scan(r.PathValue("id")); err != nil {
		http.Error(w, "Invalid workout ID", http.StatusBadRequest)
		return
	}

	var blockID pgtype.UUID
	if err := blockID.Scan(r.PathValue("exerciseID")); err != nil {
		http.Error(w, "Invalid workout exercise ID", http.StatusBadRequest)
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
		log.Printf("begin workout exercise delete transaction: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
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
		log.Printf("allocate workout exercise delete sequence: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	var currentRevision int64
	err = tx.QueryRow(ctx, `
		SELECT we.revision
		FROM workout_exercises we
		JOIN workouts w
			ON w.user_id = we.user_id
			AND w.id = we.workout_id
		WHERE we.user_id = $1 AND we.workout_id = $2 AND we.id = $3
		FOR UPDATE
	`, userID, workoutID, blockID).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Workout exercise not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("lock workout exercise for delete: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	if currentRevision != expectedRevision {
		http.Error(w, "Workout exercise has changed; reload and try again", http.StatusConflict)
		return
	}

	rows, err := tx.Query(ctx, `
		DELETE FROM workout_sets
		WHERE user_id = $1 AND workout_exercise_id = $2
		RETURNING id::text
	`, userID, blockID)
	if err != nil {
		log.Printf("delete sets of workout exercise: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}
	setIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		log.Printf("collect deleted set IDs: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM workout_exercises
		WHERE user_id = $1 AND id = $2
	`, userID, blockID); err != nil {
		log.Printf("delete workout exercise: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	var workoutRevision int64
	if err := tx.QueryRow(ctx, `
		UPDATE workouts
		SET revision = revision + 1
		WHERE user_id = $1 AND id = $2
		RETURNING revision
	`, userID, workoutID).Scan(&workoutRevision); err != nil {
		log.Printf("bump workout revision for exercise delete: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	payload, err := json.Marshal(map[string]any{
		"id":               blockID.String(),
		"workout_id":       workoutID.String(),
		"workout_revision": workoutRevision,
		"set_ids":          setIDs,
	})
	if err != nil {
		log.Printf("serialize workout exercise delete event: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO change_log
			(user_id, sequence, entity_type, entity_id, operation, revision, payload)
		VALUES ($1, $2, 'workout_exercise', $3, 'delete', $4, $5)
	`, userID, sequence, blockID, currentRevision+1, payload); err != nil {
		log.Printf("insert workout exercise delete event: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit workout exercise delete transaction: %v", err)
		http.Error(w, "Could not delete workout exercise", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
