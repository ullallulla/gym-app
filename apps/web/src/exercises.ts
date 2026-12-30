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
