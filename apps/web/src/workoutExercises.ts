import { toApiError } from "./api";

export type WorkoutExercise = {
  id: string;
  user_id: string;
  workout_id: string;
  preset_exercise_id: string | null;
  custom_exercise_id: string | null;
  exercise_name: string;
  position: number;
  revision: number;
  created_at: string;
};

export type CreateWorkoutExerciseRequest = {
  id: string;
  preset_exercise_id?: string;
  custom_exercise_id?: string;
};

export async function createWorkoutExercise(
  workoutId: string,
  request: CreateWorkoutExerciseRequest,
): Promise<WorkoutExercise> {
  const response = await fetch(`/api/workouts/${workoutId}/exercises`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }
  const workoutExercise: WorkoutExercise = await response.json();
  return workoutExercise;
}

export type ReorderWorkoutExercisesRequest = {
  exercise_ids: string[];
  expected_revision: number;
};

export type ReorderWorkoutExercisesResponse = {
  workout_id: string;
  workout_revision: number;
  exercises: { id: string; position: number; revision: number }[];
};

export async function reorderWorkoutExercises(
  workoutId: string,
  request: ReorderWorkoutExercisesRequest,
): Promise<ReorderWorkoutExercisesResponse> {
  const response = await fetch(`/api/workouts/${workoutId}/exercises/order`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }
  const result: ReorderWorkoutExercisesResponse = await response.json();
  return result;
}

export async function fetchWorkoutExercises(workoutId: string): Promise<WorkoutExercise[]> {
  const response = await fetch(`/api/workouts/${workoutId}/exercises`);
  if (!response.ok) {
    throw await toApiError(response);
  }
  const result: WorkoutExercise[] = await response.json();
  return result;
}

export async function deleteWorkoutExercise(
  workoutId: string,
  exerciseId: string,
  expectedRevision: number,
): Promise<void> {
  const url = `/api/workouts/${workoutId}/exercises/${exerciseId}?expected_revision=${expectedRevision}`;
  const response = await fetch(url, { method: "DELETE" });
  if (!response.ok && response.status !== 404) {
    throw await toApiError(response);
  }
}
