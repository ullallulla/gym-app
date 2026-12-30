package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type application struct {
	pool *pgxpool.Pool
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	response := map[string]string{
		"status": "ok",
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("failed to write health response: %v", err)
	}
}

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL must be set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		cancel()
		log.Fatalf("create database pool: %v", err)
	}

	err = pool.Ping(ctx)
	cancel()

	if err != nil {
		pool.Close()
		log.Fatalf("connect to database: %v", err)
	}

	log.Println("Database connected")

	app := &application{pool: pool}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", healthHandler)

	mux.HandleFunc("GET /api/workouts", app.listWorkouts)

	mux.HandleFunc("GET /api/exercises", app.listExercises)

	mux.HandleFunc("GET /api/workouts/{id}", app.getWorkout)

	mux.HandleFunc("GET /api/workouts/{id}/sets", app.listWorkoutSets)

	mux.HandleFunc("GET /api/workouts/{id}/exercises", app.listWorkoutExercises)

	mux.HandleFunc("POST /api/workouts", app.createWorkout)

	mux.HandleFunc("POST /api/custom-exercises", app.createCustomExercise)

	mux.HandleFunc("POST /api/workouts/{id}/sets", app.createWorkoutSet)

	mux.HandleFunc("POST /api/workouts/{id}/exercises", app.createWorkoutExercise)

	mux.HandleFunc("PUT /api/workouts/{id}", app.updateWorkout)

	mux.HandleFunc("DELETE /api/workouts/{id}", app.deleteWorkout)

	mux.HandleFunc("PUT /api/workouts/{id}/sets/{setID}", app.updateWorkoutSet)

	mux.HandleFunc("DELETE /api/workouts/{id}/sets/{setID}", app.deleteWorkoutSet)

	mux.HandleFunc("DELETE /api/workouts/{id}/exercises/{exerciseID}", app.deleteWorkoutExercise)

	mux.HandleFunc("PUT /api/custom-exercises/{id}", app.updateCustomExercise)

	mux.HandleFunc("PUT /api/workouts/{id}/exercises/order", app.reorderWorkoutExercises)

	log.Println("API listening on http://localhost:8080")
	err = http.ListenAndServe("127.0.0.1:8080", mux)
	pool.Close()

	if err != nil {
		log.Fatal(err)
	}
}
