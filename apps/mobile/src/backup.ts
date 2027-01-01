import type { SQLiteDatabase } from "expo-sqlite";
import { CustomExercise, WorkoutExerciseRow, writeInTransaction, type Workout } from "./database";
import { WorkoutSet } from "./workoutDetail";

export type Backup = {
  format: "gym-app-backup";
  version: 1;
  exported_at: string;
  workouts: Workout[];
  workout_exercises: WorkoutExerciseRow[];
  workout_sets: WorkoutSet[];
  custom_exercises: CustomExercise[];
};

export async function createBackup(db: SQLiteDatabase): Promise<Backup> {
  let workouts: Workout[] = [];
  let workoutExercises: WorkoutExerciseRow[] = [];
  let workoutSets: WorkoutSet[] = [];
  let customExercises: CustomExercise[] = [];

  await writeInTransaction(db, async () => {
    workouts = await db.getAllAsync<Workout>(
      `SELECT id, name, started_at, created_at, revision
      FROM workouts
      ORDER BY id`,
    );
    workoutExercises = await db.getAllAsync<WorkoutExerciseRow>(
      `SELECT id, workout_id, preset_exercise_id, custom_exercise_id, position, revision, created_at
    FROM workout_exercises
    ORDER BY id`,
    );
    workoutSets = await db.getAllAsync<WorkoutSet>(
      `SELECT id, workout_exercise_id, position, reps, weight_kg, completed_at, created_at, revision
      FROM workout_sets
      ORDER BY id`,
    );
    customExercises = await db.getAllAsync<CustomExercise>(
      `SELECT id, name, created_at, archived_at, revision
      FROM custom_exercises
      ORDER BY id`,
    );
  });
  return {
    format: "gym-app-backup",
    version: 1,
    exported_at: new Date().toISOString(),
    workouts,
    workout_exercises: workoutExercises,
    workout_sets: workoutSets,
    custom_exercises: customExercises,
  };
}
