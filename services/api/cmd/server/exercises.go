package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type PresetExercise struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CustomExercise struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Revision  int64     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
}

type ExerciseLibraryResponse struct {
	Presets []PresetExercise `json:"presets"`
	Custom  []CustomExercise `json:"custom"`
}

type CreateCustomExerciseRequest struct {
	ID   *string `json:"id"`
	Name string  `json:"name"`
}

type CreateCustomExerciseHashInput struct {
	Operation string `json:"operation"`
	Name      string `json:"name"`
}

type UpdateCustomExerciseRequest struct {
	Name             string `json:"name"`
	ExpectedRevision int64  `json:"expected_revision"`
}

func (app *application) listExercises(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	presets, err := app.listPresetExercises(ctx)

	if err != nil {
		log.Printf("query preset exercises: %v", err)
		http.Error(w, "Could not load preset exercises", http.StatusInternalServerError)
		return
	}

	customs, err := app.listCustomExercises(ctx, "local-dev")

	if err != nil {
		log.Printf("query custom exercises: %v", err)
		http.Error(w, "Could not load custom exercises", http.StatusInternalServerError)
		return
	}

	response := ExerciseLibraryResponse{
		Presets: presets,
		Custom:  customs,
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("failed to write exercises response: %v", err)
	}

}

func (app *application) listPresetExercises(ctx context.Context) ([]PresetExercise, error) {
	rows, err := app.pool.Query(ctx, `
		SELECT id::text, name
		FROM preset_exercises
		ORDER BY lower(btrim(name)), id
	`)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	presets := make([]PresetExercise, 0)
	for rows.Next() {
		var preset PresetExercise
		if err := rows.Scan(
			&preset.ID,
			&preset.Name,
		); err != nil {
			return nil, err
		}
		presets = append(presets, preset)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return presets, nil
}

func (app *application) listCustomExercises(ctx context.Context, userID string) ([]CustomExercise, error) {
	rows, err := app.pool.Query(ctx, `
		SELECT id::text, user_id, name, revision, created_at
		FROM custom_exercises
		WHERE user_id = $1 AND archived_at IS NULL
		ORDER BY lower(btrim(name)), id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	customs := make([]CustomExercise, 0)

	for rows.Next() {
		var custom CustomExercise
		if err := rows.Scan(
			&custom.ID,
			&custom.UserID,
			&custom.Name,
			&custom.Revision,
			&custom.CreatedAt,
		); err != nil {
			return nil, err
		}
		custom.CreatedAt = custom.CreatedAt.UTC()
		customs = append(customs, custom)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return customs, nil
}

func (app *application) createCustomExercise(w http.ResponseWriter, r *http.Request) {
	var request CreateCustomExerciseRequest
	var extra any
	var exerciseID pgtype.UUID
	var requestHash string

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
		http.Error(w, "Exercise name is required", http.StatusBadRequest)
		return
	}

	if request.ID != nil {
		if err := exerciseID.Scan(*request.ID); err != nil {
			http.Error(w, "Invalid exercise ID", http.StatusBadRequest)
			return
		}
	}

	if exerciseID.Valid {
		var err error
		requestHash, err = hashOperationRequest(CreateCustomExerciseHashInput{
			Operation: "create_custom_exercise",
			Name:      request.Name,
		})
		if err != nil {
			log.Printf("hash custom exercise request: %v", err)
			http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := app.pool.Begin(ctx)

	if err != nil {
		log.Printf("begin custom exercise transaction: %v", err)
		http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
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
		log.Printf("allocate exercise change sequence: %v", err)
		http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
		return
	}
	if exerciseID.Valid {
		op, found, err := lookupProcessedOperation(ctx, tx, userID, exerciseID)

		if err != nil {
			log.Printf("lookup custom exercise operation: %v", err)
			http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
			return
		}
		if found {
			if op.RequestHash == requestHash && op.EntityType == "custom_exercise" {
				var existing CustomExercise
				err := tx.QueryRow(ctx, `
					SELECT id::text, user_id, name, revision, created_at
					FROM custom_exercises
					WHERE user_id = $1 AND id = $2
				`, userID, op.EntityID).Scan(
					&existing.ID,
					&existing.UserID,
					&existing.Name,
					&existing.Revision,
					&existing.CreatedAt,
				)
				if err != nil {
					log.Printf("load retried custom exercise: %v", err)
					http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
					return
				}
				existing.CreatedAt = existing.CreatedAt.UTC()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				if err := json.NewEncoder(w).Encode(existing); err != nil {
					log.Printf("write custom exercise retry response: %v", err)
				}
				return
			}
			http.Error(w, "Exercise ID conflicts with this request", http.StatusConflict)
			return
		}
	}
	var customExercises CustomExercise
	customQuery := `INSERT INTO custom_exercises (user_id, name, id)
	VALUES ($1, $2, COALESCE($3::uuid, gen_random_uuid()))
	RETURNING id::text, user_id, name, revision, created_at`

	err = tx.QueryRow(ctx, customQuery, userID, request.Name, exerciseID).Scan(
		&customExercises.ID,
		&customExercises.UserID,
		&customExercises.Name,
		&customExercises.Revision,
		&customExercises.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch pgErr.ConstraintName {
			case "custom_exercises_pkey":
				http.Error(w, "Exercise ID conflicts with this request", http.StatusConflict)
				return
			case "custom_exercises_active_name_unique_idx":
				http.Error(w, "An active custom exercise with this name already exists", http.StatusConflict)
				return
			}
		}

		log.Printf("insert custom exercise: %v", err)
		http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
		return
	}

	customExercises.CreatedAt = customExercises.CreatedAt.UTC()

	if exerciseID.Valid {
		err := recordProcessedOperation(ctx, tx, userID, exerciseID, requestHash, "custom_exercise", customExercises.ID)
		if err != nil {
			log.Printf("record custom exercise operation: %v", err)
			http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
			return
		}
	}

	payload, err := json.Marshal(customExercises)
	if err != nil {
		log.Printf("serialize custom exercise: %v", err)
		http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
		return
	}

	changeQuery := `INSERT INTO change_log
	(user_id, sequence, entity_type, entity_id, operation, revision, payload)
	VALUES ($1, $2, 'custom_exercise', $3, 'create', $4, $5)`

	if _, err := tx.Exec(
		ctx,
		changeQuery,
		userID,
		sequence,
		customExercises.ID,
		customExercises.Revision,
		payload,
	); err != nil {
		log.Printf("inserting change log event: %v", err)
		http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit database changes: %v", err)
		http.Error(w, "Could not create custom exercise", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(customExercises); err != nil {
		log.Printf("failed to write custom exercise request response: %v", err)
	}
}

func (app *application) updateCustomExercise(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var exerciseID pgtype.UUID
	var request UpdateCustomExerciseRequest
	var extra any

	if err := exerciseID.Scan(id); err != nil {
		http.Error(w, "Invalid exercise ID", http.StatusBadRequest)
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
		http.Error(w, "Exercise name is required", http.StatusBadRequest)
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
		log.Printf(`begin custom exercise transaction: %v`, err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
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
		log.Printf("allocate custom exercise change sequence: %v", err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
		return
	}

	var currentRevision int64
	selectQuery := `SELECT revision
	FROM custom_exercises
	WHERE user_id = $1 AND id = $2 AND archived_at IS NULL
	FOR UPDATE`

	err = tx.QueryRow(ctx, selectQuery, userID, exerciseID).Scan(&currentRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Custom exercise not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("load custom exercise for update: %v", err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
		return
	}

	if currentRevision != request.ExpectedRevision {
		http.Error(w, "Custom exercise has changed; reload and try again", http.StatusConflict)
		return
	}

	var customExercise CustomExercise

	updateQuery := `UPDATE custom_exercises
	SET name = $1, revision = revision + 1
	WHERE user_id = $2 AND id = $3 AND archived_at IS NULL
	RETURNING id::text, user_id, name, revision, created_at`

	err = tx.QueryRow(ctx, updateQuery, request.Name, userID, exerciseID).Scan(
		&customExercise.ID,
		&customExercise.UserID,
		&customExercise.Name,
		&customExercise.Revision,
		&customExercise.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "custom_exercises_active_name_unique_idx" {
				http.Error(w, "An active custom exercise with this name already exists", http.StatusConflict)
				return
			}
		}

		log.Printf("update custom exercise: %v", err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
		return
	}

	customExercise.CreatedAt = customExercise.CreatedAt.UTC()

	payload, err := json.Marshal(customExercise)

	if err != nil {
		log.Printf("serialize custom exercise: %v", err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
		return
	}

	changeQuery := `INSERT INTO change_log
	(user_id, sequence, entity_type, entity_id, operation, revision, payload)
	VALUES ($1, $2, 'custom_exercise', $3, 'update', $4, $5)`

	_, err = tx.Exec(ctx, changeQuery, userID, sequence, customExercise.ID, customExercise.Revision, payload)
	if err != nil {
		log.Printf("inserting change log event: %v", err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit custom exercise update transaction failed: %v", err)
		http.Error(w, "Could not update custom exercise", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(customExercise); err != nil {
		log.Printf("write custom exercise response: %v", err)
	}
}
