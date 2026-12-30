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

export async function fetchWorkoutExercises(workoutId: string): Promise<WorkoutExercise[]> {
  const response = await fetch(`/api/workouts/${workoutId}/exercises`);
  if (!response.ok) {
    throw await toApiError(response);
  }
  const result: WorkoutExercise[] = await response.json();
  return result;
}
