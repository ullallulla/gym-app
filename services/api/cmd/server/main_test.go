package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthHandler(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	recorder := httptest.NewRecorder()

	healthHandler(recorder, request)

	response := recorder.Result()
	defer response.Body.Close()

	var body map[string]string
	err := json.NewDecoder(response.Body).Decode(&body)

	if err != nil {
		t.Fatalf("decode health response: %v", err)
	}

	if body["status"] != "ok" {
		t.Fatalf("status from body was '%v', expected 'ok'", body["status"])
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}

	if response.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type is %v, expected 'application/json'", response.Header.Get("Content-Type"))
	}
}

func TestCreateWorkoutRejectsInvalidInput(t *testing.T) {
	type testCase struct {
		name     string
		body     string
		wantBody string
	}

	tests := []testCase{
		{
			name:     "blank name",
			body:     `{"name":"   ","started_at":"2026-10-28T12:00:00Z"}`,
			wantBody: "Workout name is required\n",
		},
		{
			name:     "missing start time",
			body:     `{"name":"Push day"}`,
			wantBody: "Workout start time is required\n",
		},
		{
			name:     "malformed JSON",
			body:     `{name:`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "unknown field",
			body:     `{"name":"Push day","started_at":"2026-10-28T12:00:00Z","extra":true}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "extra JSON value",
			body:     `{"name":"Push day","started_at":"2026-10-28T12:00:00Z"} {}`,
			wantBody: "Request body must contain a single JSON value\n",
		},
		{
			name:     "blank ID",
			body:     `{"name":"Push day","started_at":"2026-10-28T12:00:00Z", "id":""}`,
			wantBody: "Invalid workout ID\n",
		},
		{
			name:     "invalid ID",
			body:     `{"name":"Push day","started_at":"2026-10-28T12:00:00Z", "id":"not-a-uuid"}`,
			wantBody: "Invalid workout ID\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/workouts",
				strings.NewReader(tc.body),
			)
			recorder := httptest.NewRecorder()

			app.createWorkout(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"status = %d, want %d",
					recorder.Code,
					http.StatusBadRequest,
				)
			}

			if recorder.Body.String() != tc.wantBody {
				t.Fatalf(
					"body = %q, want %q",
					recorder.Body.String(),
					tc.wantBody,
				)
			}
		})
	}
}

func TestUpdateWorkoutRejectsInvalidInput(t *testing.T) {
	validID := "00000000-0000-0000-0000-000000000001"
	tests := []struct {
		name, id, body, wantBody string
	}{
		{"invalid workout ID", "not-a-uuid", `{"name":"Push","expected_revision":1}`, "Invalid workout ID\n"},
		{"malformed JSON", validID, `{"name":`, "Invalid request body\n"},
		{"unknown field", validID, `{"name":"Push","expected_revision":1,"extra":true}`, "Invalid request body\n"},
		{"extra JSON value", validID, `{"name":"Push","expected_revision":1} {}`, "Request body must contain a single JSON value\n"},
		{"blank name", validID, `{"name":"   ","expected_revision":1}`, "Workout name is required\n"},
		{"missing revision", validID, `{"name":"Push"}`, "expected revision must be greater than 0\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}
			rec := doJSON(t, app.updateWorkout, http.MethodPut, "/api/workouts/"+tc.id, tc.body,
				map[string]string{"id": tc.id}, http.StatusBadRequest)
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("body was %q, expected %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestDeleteWorkoutRejectsInvalidInput(t *testing.T) {
	validID := "00000000-0000-0000-0000-000000000001"
	tests := []struct {
		name, id, query, wantBody string
	}{
		{"invalid workout ID", "not-a-uuid", "?expected_revision=1", "Invalid workout ID\n"},
		{"missing revision", validID, "", "expected revision must be greater than zero\n"},
		{"zero revision", validID, "?expected_revision=0", "expected revision must be greater than zero\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}
			rec := doJSON(t, app.deleteWorkout, http.MethodDelete, "/api/workouts/"+tc.id+tc.query, "",
				map[string]string{"id": tc.id}, http.StatusBadRequest)
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("body was %q, expected %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestCreateWorkoutSetRequestValidate(t *testing.T) {
	const repsError = "reps must be greater than zero"
	const weightError = "weight must be finite and zero or greater"

	tests := []struct {
		name      string
		request   CreateWorkoutSetRequest
		wantError string
	}{
		{"filled", CreateWorkoutSetRequest{Reps: new(8), WeightKg: new(22.5)}, ""},
		{"blank fields", CreateWorkoutSetRequest{}, ""},
		{"zero weight", CreateWorkoutSetRequest{Reps: new(8), WeightKg: new(0.0)}, ""},
		{"maximum reps", CreateWorkoutSetRequest{Reps: new(math.MaxInt32)}, ""},
		{"reps above database maximum", CreateWorkoutSetRequest{Reps: new(math.MaxInt32 + 1)}, "reps must be 2147483647 or less"},
		{"zero reps", CreateWorkoutSetRequest{Reps: new(0)}, repsError},
		{"negative reps", CreateWorkoutSetRequest{Reps: new(-1)}, repsError},
		{"negative weight", CreateWorkoutSetRequest{WeightKg: new(-0.5)}, weightError},
		{"NaN weight", CreateWorkoutSetRequest{WeightKg: new(math.NaN())}, weightError},
		{"infinite weight", CreateWorkoutSetRequest{WeightKg: new(math.Inf(1))}, weightError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			if err := tc.request.validate(); err != nil {
				got = err.Error()
			}
			if got != tc.wantError {
				t.Fatalf("error = %q, want %q", got, tc.wantError)
			}
		})
	}
}

func TestUpdateWorkoutSetRequestValidate(t *testing.T) {
	const completeError = "reps and weight are required to complete a set"
	const revisionError = "expected revision must be greater than zero"
	completedAt := new(time.Date(2026, 12, 29, 18, 5, 0, 0, time.UTC))

	tests := []struct {
		name      string
		request   UpdateWorkoutSetRequest
		wantError string
	}{
		{"completed", UpdateWorkoutSetRequest{new(8), new(60.0), completedAt, 1}, ""},
		{"completed with zero weight", UpdateWorkoutSetRequest{new(8), new(0.0), completedAt, 1}, ""},
		{"unchecked and blank", UpdateWorkoutSetRequest{nil, nil, nil, 1}, ""},
		{"completed without reps", UpdateWorkoutSetRequest{nil, new(60.0), completedAt, 1}, completeError},
		{"completed without weight", UpdateWorkoutSetRequest{new(8), nil, completedAt, 1}, completeError},
		{"zero reps", UpdateWorkoutSetRequest{new(0), new(60.0), nil, 1}, "reps must be greater than zero"},
		{"zero revision", UpdateWorkoutSetRequest{new(8), new(60.0), nil, 0}, revisionError},
		{"negative revision", UpdateWorkoutSetRequest{new(8), new(60.0), nil, -1}, revisionError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			if err := tc.request.validate(); err != nil {
				got = err.Error()
			}
			if got != tc.wantError {
				t.Fatalf("error = %q, want %q", got, tc.wantError)
			}
		})
	}
}

func TestCreateWorkoutSetRejectsInvalidInput(t *testing.T) {
	type testCase struct {
		name     string
		id       string
		body     string
		wantBody string
	}

	tests := []testCase{
		{
			name:     "invalid workout ID",
			id:       "not-a-uuid",
			body:     `{"workout_exercise_id":"00000000-0000-0000-0000-000000000002","reps":8,"weight_kg":22.5}`,
			wantBody: "Invalid workout ID\n",
		},
		{
			name:     "missing workout exercise ID",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":8,"weight_kg":22.5}`,
			wantBody: "Invalid workout exercise ID\n",
		},
		{
			name:     "zero reps",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"workout_exercise_id":"00000000-0000-0000-0000-000000000002","reps":0,"weight_kg":22.5}`,
			wantBody: "reps must be greater than zero\n",
		},
		{
			name:     "malformed JSON",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"workout_exercise_id":`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "unknown field",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"workout_exercise_id":"00000000-0000-0000-0000-000000000002","reps":8,"weight_kg":22.5, "extra":true}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "extra JSON value",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"workout_exercise_id":"00000000-0000-0000-0000-000000000002","reps":8,"weight_kg":22.5} {}`,
			wantBody: "Request body must contain a single JSON value\n",
		},
		{
			name:     "oversized body",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"workout_exercise_id":"` + strings.Repeat("x", 1024*1024) + `","reps":8,"weight_kg":22.5}`,
			wantBody: "Invalid request body\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/workouts/"+tc.id+"/sets",
				strings.NewReader(tc.body),
			)
			request.SetPathValue("id", tc.id)
			recorder := httptest.NewRecorder()

			app.createWorkoutSet(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"status = %d, want %d",
					recorder.Code,
					http.StatusBadRequest,
				)
			}

			if recorder.Body.String() != tc.wantBody {
				t.Fatalf(
					"body = %q, want %q",
					recorder.Body.String(),
					tc.wantBody,
				)
			}
		})
	}
}

func TestUpdateWorkoutSetRejectsInvalidInput(t *testing.T) {
	type testCase struct {
		name     string
		id       string
		setID    string
		body     string
		wantBody string
	}

	tests := []testCase{
		{
			name:     "extra JSON value",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":8,"weight_kg":22.5, "expected_revision":1} {}`,
			wantBody: "Request body must contain a single JSON value\n",
		},
		{
			name:     "invalid workout ID",
			id:       "not-a-uuid",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":8,"weight_kg":22.5, "expected_revision":1}`,
			wantBody: "Invalid workout ID\n",
		},
		{
			name:     "invalid set ID",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "not-a-uuid",
			body:     `{"reps":8,"weight_kg":22.5, "expected_revision":1}`,
			wantBody: "Invalid workout set ID\n",
		},
		{
			name:     "malformed JSON",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "unknown fields",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":8,"weight_kg":22.5, "expected_revision":1, "extra": true}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "oversized body",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"completed_at":"` + strings.Repeat("x", 1024*1024) + `","reps":8,"weight_kg":22.5, "expected_revision":1}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "missing expected_revision",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":8,"weight_kg":22.5}`,
			wantBody: "expected revision must be greater than zero\n",
		},
		{
			name:     "zero reps",
			id:       "00000000-0000-0000-0000-000000000001",
			setID:    "00000000-0000-0000-0000-000000000001",
			body:     `{"reps":0,"weight_kg":22.5, "expected_revision":1}`,
			wantBody: "reps must be greater than zero\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}
			request := httptest.NewRequest(
				http.MethodPut,
				"/api/workouts/"+tc.id+"/sets/"+tc.setID,
				strings.NewReader(tc.body),
			)
			request.SetPathValue("id", tc.id)
			request.SetPathValue("setID", tc.setID)

			recorder := httptest.NewRecorder()

			app.updateWorkoutSet(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status %v, expected %v", recorder.Code, http.StatusBadRequest)
			}

			if recorder.Body.String() != tc.wantBody {
				t.Fatalf("body was %q, expected %q", recorder.Body.String(), tc.wantBody)
			}

		})
	}
}

func TestDeleteWorkoutSetRejectsInvalidInput(t *testing.T) {
	validID := "00000000-0000-0000-0000-000000000001"
	tests := []struct {
		name, id, setID, query, wantBody string
	}{
		{"invalid workout ID", "not-a-uuid", validID, "?expected_revision=1", "Invalid workout ID\n"},
		{"invalid set ID", validID, "not-a-uuid", "?expected_revision=1", "Invalid workout set ID\n"},
		{"missing revision", validID, validID, "", "expected revision must be greater than zero\n"},
		{"zero revision", validID, validID, "?expected_revision=0", "expected revision must be greater than zero\n"},
		{"non-numeric revision", validID, validID, "?expected_revision=two", "expected revision must be greater than zero\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}
			rec := doJSON(t, app.deleteWorkoutSet, http.MethodDelete,
				"/api/workouts/"+tc.id+"/sets/"+tc.setID+tc.query, "",
				map[string]string{"id": tc.id, "setID": tc.setID}, http.StatusBadRequest)
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("body was %q, expected %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestDeleteWorkoutExerciseRejectsInvalidInput(t *testing.T) {
	validID := "00000000-0000-0000-0000-000000000001"
	tests := []struct {
		name, id, exerciseID, query, wantBody string
	}{
		{"invalid workout ID", "not-a-uuid", validID, "?expected_revision=1", "Invalid workout ID\n"},
		{"invalid exercise ID", validID, "not-a-uuid", "?expected_revision=1", "Invalid workout exercise ID\n"},
		{"missing revision", validID, validID, "", "expected revision must be greater than zero\n"},
		{"zero revision", validID, validID, "?expected_revision=0", "expected revision must be greater than zero\n"},
		{"non-numeric revision", validID, validID, "?expected_revision=two", "expected revision must be greater than zero\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}
			rec := doJSON(t, app.deleteWorkoutExercise, http.MethodDelete,
				"/api/workouts/"+tc.id+"/exercises/"+tc.exerciseID+tc.query, "",
				map[string]string{"id": tc.id, "exerciseID": tc.exerciseID}, http.StatusBadRequest)
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("body was %q, expected %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestCreateCustomExerciseRejectsInvalidInput(t *testing.T) {
	type testCase struct {
		name     string
		body     string
		wantBody string
	}

	tests := []testCase{
		{
			name:     "blank name",
			body:     `{"name": "   "}`,
			wantBody: "Exercise name is required\n",
		},
		{
			name:     "oversized body",
			body:     `{"name":"` + strings.Repeat("x", 1024*1024) + `"}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "malformed JSON",
			body:     `{"name":`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "unknown fields",
			body:     `{"name":"Bench press", "extra": true}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "blank ID",
			body:     `{"name":"Bench press", "id":""}`,
			wantBody: "Invalid exercise ID\n",
		},
		{
			name:     "invalid ID",
			body:     `{"name":"Bench press", "id":"not-a-uuid"}`,
			wantBody: "Invalid exercise ID\n",
		},
		{
			name:     "extra JSON value",
			body:     `{"name":"Bench press"} {}`,
			wantBody: "Request body must contain a single JSON value\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/custom-exercises",
				strings.NewReader(tc.body),
			)
			recorder := httptest.NewRecorder()

			app.createCustomExercise(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"status = %d, want %d",
					recorder.Code,
					http.StatusBadRequest,
				)
			}

			if recorder.Body.String() != tc.wantBody {
				t.Fatalf(
					"body = %q, want %q",
					recorder.Body.String(),
					tc.wantBody,
				)
			}
		})
	}
}

func TestUpdateCustomExerciseRejectsInvalidInput(t *testing.T) {
	type testCase struct {
		name     string
		id       string
		body     string
		wantBody string
	}

	tests := []testCase{
		{
			name:     "invalid exercise ID",
			id:       "not-a-uuid",
			body:     `{"name": "Bench press", "expected_revision": 1}`,
			wantBody: "Invalid exercise ID\n",
		},
		{
			name:     "malformatted JSON",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name":`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "unknown field",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name": "Bench press", "expected_revision": 1, "extra": true}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "oversized body",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name":"` + strings.Repeat("x", 1024*1024) + `", "expected_revision": 1}`,
			wantBody: "Invalid request body\n",
		},
		{
			name:     "extra JSON value",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name": "Bench press", "expected_revision": 1} {}`,
			wantBody: "Request body must contain a single JSON value\n",
		},
		{
			name:     "blank name",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name": "  ", "expected_revision": 1}`,
			wantBody: "Exercise name is required\n",
		},
		{
			name:     "blank revision",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name": "Bench press"}`,
			wantBody: "expected revision must be greater than 0\n",
		},
		{
			name:     "zero revision",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name": "Bench press", "expected_revision": 0}`,
			wantBody: "expected revision must be greater than 0\n",
		},
		{
			name:     "negative revision",
			id:       "00000000-0000-0000-0000-000000000001",
			body:     `{"name": "Bench press", "expected_revision": -1}`,
			wantBody: "expected revision must be greater than 0\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &application{}

			request := httptest.NewRequest(
				http.MethodPut,
				"/api/custom-exercises/"+tc.id,
				strings.NewReader(tc.body),
			)

			request.SetPathValue("id", tc.id)

			recorder := httptest.NewRecorder()

			app.updateCustomExercise(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"status = %d, want %d",
					recorder.Code,
					http.StatusBadRequest,
				)
			}

			if recorder.Body.String() != tc.wantBody {
				t.Fatalf(
					"body = %q, want %q",
					recorder.Body.String(),
					tc.wantBody,
				)
			}
		})
	}

}
