import { toApiError } from "./api";

export type WorkoutSet = {
  id: string;
  user_id: string;
  workout_exercise_id: string;
  position: number;
  reps: number | null;
  weight_kg: number | null;
  completed_at: string | null;
  created_at: string;
  revision: number;
};

export type CreateWorkoutSetRequest = {
  id?: string;
  workout_exercise_id: string;
  reps: number | null;
  weight_kg: number | null;
};

export type UpdateWorkoutSetRequest = {
  reps: number | null;
  weight_kg: number | null;
  completed_at: string | null;
  expected_revision: number;
};

export async function fetchWorkoutSets(workoutId: string): Promise<WorkoutSet[]> {
  const url = `/api/workouts/${workoutId}/sets`;

  const response = await fetch(url);

  if (!response.ok) {
    throw await toApiError(response);
  }
  const result = await response.json();
  return result;
}

export async function createWorkoutSet(
  workoutId: string,
  request: CreateWorkoutSetRequest,
): Promise<WorkoutSet> {
  const url = `/api/workouts/${workoutId}/sets`;
  const response = await fetch(url, {
    method: "POST",
    headers: { "Content-type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }

  const workoutSet: WorkoutSet = await response.json();

  return workoutSet;
}

export async function updateWorkoutSet(
  workoutId: string,
  setId: string,
  request: UpdateWorkoutSetRequest,
): Promise<WorkoutSet> {
  const url = `/api/workouts/${workoutId}/sets/${setId}`;
  const response = await fetch(url, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }

  const workoutSet: WorkoutSet = await response.json();

  return workoutSet;
}

export async function deleteWorkoutSet(
  workoutId: string,
  setId: string,
  expectedRevision: number,
): Promise<void> {
  const url = `/api/workouts/${workoutId}/sets/${setId}?expected_revision=${expectedRevision}`;
  const response = await fetch(url, { method: "DELETE" });
  if (!response.ok && response.status !== 404) {
    throw await toApiError(response);
  }
}
