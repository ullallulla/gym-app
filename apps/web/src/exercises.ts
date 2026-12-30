import { toApiError } from "./api";

export type PresetExercise = {
  id: string;
  name: string;
};

export type CustomExercise = {
  id: string;
  user_id: string;
  name: string;
  revision: number;
  created_at: string;
};

export type ExerciseLibrary = {
  presets: PresetExercise[];
  custom: CustomExercise[];
};

export type ExerciseChoice = { kind: "preset" | "custom"; id: string };

export async function fetchExerciseLibrary(): Promise<ExerciseLibrary> {
  const response = await fetch("/api/exercises");
  if (!response.ok) {
    throw await toApiError(response);
  }
  const library: ExerciseLibrary = await response.json();
  return library;
}

export type CreateCustomExerciseRequest = { id: string; name: string };

export async function createCustomExercise(
  request: CreateCustomExerciseRequest,
): Promise<CustomExercise> {
  const response = await fetch("/api/custom-exercises", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }
  const exercise: CustomExercise = await response.json();
  return exercise;
}

export type UpdateCustomExerciseRequest = { name: string; expected_revision: number };

export async function updateCustomExercise(
  exerciseId: string,
  request: UpdateCustomExerciseRequest,
): Promise<CustomExercise> {
  const response = await fetch(`/api/custom-exercises/${exerciseId}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }
  const exercise: CustomExercise = await response.json();
  return exercise;
}
