package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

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

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(workoutExercises); err != nil {
		log.Printf("failed to write workout exercises response: %v", err)
	}

}
