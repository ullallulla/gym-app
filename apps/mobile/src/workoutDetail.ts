import * as Crypto from "expo-crypto";
import type { SQLiteDatabase } from "expo-sqlite";
import { writeInTransaction } from "./database";

export type ExerciseChoice = {
  id: string;
  name: string;
  kind: "preset" | "custom";
};

export type WorkoutSet = {
  id: string;
  workout_exercise_id: string;
  position: number;
  reps: number | null;
  weight_kg: number | null;
  completed_at: string | null;
  created_at: string;
  revision: number;
};

export type WorkoutExercise = {
  id: string;
  exercise_name: string;
  position: number;
  revision: number;
  sets: WorkoutSet[];
};

export type SetValues = Pick<WorkoutSet, "reps" | "weight_kg" | "completed_at">;

export async function listExerciseChoices(db: SQLiteDatabase): Promise<ExerciseChoice[]> {
  const choices = await db.getAllAsync<ExerciseChoice>(`
    SELECT id, name, 'preset' AS kind FROM preset_exercises
    UNION ALL
    SELECT id, name, 'custom' AS kind FROM custom_exercises WHERE archived_at IS NULL
  `);
  return choices.sort((a, b) => a.name.localeCompare(b.name));
}

export async function listWorkoutExercises(
  db: SQLiteDatabase,
  workoutId: string,
): Promise<WorkoutExercise[]> {
  const exercises = await db.getAllAsync<Omit<WorkoutExercise, "sets">>(
    `SELECT we.id, COALESCE(pe.name, ce.name) AS exercise_name, we.position, we.revision
    FROM workout_exercises we
    LEFT JOIN preset_exercises pe ON pe.id = we.preset_exercise_id
    LEFT JOIN custom_exercises ce ON ce.id = we.custom_exercise_id
    WHERE we.workout_id = ?
    ORDER BY we.position, we.id`,
    workoutId,
  );
  const sets = await db.getAllAsync<WorkoutSet>(
    `SELECT ws.*
    FROM workout_sets ws
    JOIN workout_exercises we ON we.id = ws.workout_exercise_id
    WHERE we.workout_id = ?
    ORDER BY ws.position, ws.id`,
    workoutId,
  );
  return exercises.map((exercise) => ({
    ...exercise,
    sets: sets.filter((set) => set.workout_exercise_id === exercise.id),
  }));
}

export async function createCustomExercise(
  db: SQLiteDatabase,
  name: string,
): Promise<ExerciseChoice> {
  const choice: ExerciseChoice = { id: Crypto.randomUUID(), name: name.trim(), kind: "custom" };
  await writeInTransaction(db, async () => {
    const existing = await db.getAllAsync<{ name: string }>(
      "SELECT name FROM custom_exercises WHERE archived_at IS NULL",
    );
    if (existing.some((exercise) => exercise.name.toLowerCase() === choice.name.toLowerCase())) {
      throw new Error("You already have an exercise with this name.");
    }
    await db.runAsync(
      "INSERT INTO custom_exercises (id, name, created_at) VALUES (?, ?, ?)",
      choice.id,
      choice.name,
      new Date().toISOString(),
    );
  });
  return choice;
}

export function addWorkoutExercise(
  db: SQLiteDatabase,
  workoutId: string,
  choice: ExerciseChoice,
): Promise<void> {
  return writeInTransaction(db, async () => {
    await db.runAsync(
      `INSERT INTO workout_exercises
        (id, workout_id, preset_exercise_id, custom_exercise_id, position, created_at)
      VALUES (?, ?, ?, ?,
        (SELECT COALESCE(MAX(position), 0) + 1 FROM workout_exercises WHERE workout_id = ?), ?)`,
      Crypto.randomUUID(),
      workoutId,
      choice.kind === "preset" ? choice.id : null,
      choice.kind === "custom" ? choice.id : null,
      workoutId,
      new Date().toISOString(),
    );
    await db.runAsync("UPDATE workouts SET revision = revision + 1 WHERE id = ?", workoutId);
  });
}

async function bumpExerciseRevision(db: SQLiteDatabase, exerciseId: string): Promise<void> {
  await db.runAsync(
    "UPDATE workout_exercises SET revision = revision + 1 WHERE id = ?",
    exerciseId,
  );
}

export function addWorkoutSet(db: SQLiteDatabase, exerciseId: string): Promise<void> {
  return writeInTransaction(db, async () => {
    const previous = await db.getFirstAsync<Pick<WorkoutSet, "position" | "reps" | "weight_kg">>(
      `SELECT position, reps, weight_kg
      FROM workout_sets
      WHERE workout_exercise_id = ?
      ORDER BY position DESC, id DESC
      LIMIT 1`,
      exerciseId,
    );
    await db.runAsync(
      `INSERT INTO workout_sets (id, workout_exercise_id, position, reps, weight_kg, created_at)
      VALUES (?, ?, ?, ?, ?, ?)`,
      Crypto.randomUUID(),
      exerciseId,
      (previous?.position ?? 0) + 1,
      previous?.reps ?? null,
      previous?.weight_kg ?? null,
      new Date().toISOString(),
    );
    await bumpExerciseRevision(db, exerciseId);
  });
}

export function updateWorkoutSet(
  db: SQLiteDatabase,
  set: WorkoutSet,
  values: SetValues,
): Promise<void> {
  return writeInTransaction(db, async () => {
    await db.runAsync(
      `UPDATE workout_sets
      SET reps = ?, weight_kg = ?, completed_at = ?, revision = revision + 1
      WHERE id = ?`,
      values.reps,
      values.weight_kg,
      values.completed_at,
      set.id,
    );
    await bumpExerciseRevision(db, set.workout_exercise_id);
  });
}

export function deleteWorkoutSet(db: SQLiteDatabase, set: WorkoutSet): Promise<void> {
  return writeInTransaction(db, async () => {
    await db.runAsync("DELETE FROM workout_sets WHERE id = ?", set.id);
    await bumpExerciseRevision(db, set.workout_exercise_id);
  });
}

export function deleteWorkout(db: SQLiteDatabase, workoutId: string): Promise<void> {
  return writeInTransaction(db, async () => {
    await db.runAsync(
      `DELETE FROM workout_sets
      WHERE workout_exercise_id IN (
        SELECT id FROM workout_exercises WHERE workout_id = ?
      )`,
      workoutId,
    );
    await db.runAsync(
      `DELETE FROM workout_exercises
        WHERE workout_id = ?`,
      workoutId,
    );
    await db.runAsync(
      `DELETE FROM workouts
      WHERE id = ?`,
      workoutId,
    );
  });
}

export function deleteWorkoutExercise(
  db: SQLiteDatabase,
  workoutId: string,
  exerciseId: string,
): Promise<void> {
  return writeInTransaction(db, async () => {
    await db.runAsync(
      `DELETE FROM workout_sets
      WHERE workout_exercise_id = ?`,
      exerciseId,
    );
    await db.runAsync(
      `DELETE FROM workout_exercises
      WHERE id = ? AND workout_id = ?`,
      exerciseId,
      workoutId,
    );
    await db.runAsync(
      `UPDATE workouts
      SET revision = revision + 1
      WHERE id = ?`,
      workoutId,
    );
  });
}

export function renameWorkout(db: SQLiteDatabase, workoutId: string, name: string): Promise<void> {
  return writeInTransaction(db, async () => {
    name = name.trim();
    if (name === "") {
      throw new Error("Enter a workout name.");
    }

    const result = await db.runAsync(
      `UPDATE workouts
      SET name = ?, revision = revision + 1
      WHERE id = ?`,
      name,
      workoutId,
    );

    if (result.changes === 0) {
      throw new Error("This workout no longer exists.");
    }
  });
}

export function reorderWorkoutExercises(
  db: SQLiteDatabase,
  workoutId: string,
  exerciseIds: string[],
): Promise<void> {
  return writeInTransaction(db, async () => {
    const blocks = await db.getAllAsync<{ id: string }>(
      `SELECT id FROM workout_exercises WHERE workout_id = ?`,
      workoutId,
    );
    const uniqueIds = new Set(exerciseIds);
    if (
      exerciseIds.length !== blocks.length ||
      uniqueIds.size !== blocks.length ||
      !blocks.every((block) => uniqueIds.has(block.id))
    ) {
      throw new Error("The exercises have changed. Try again.");
    }
    for (const [index, id] of exerciseIds.entries()) {
      await db.runAsync(
        `UPDATE workout_exercises
        SET position = ?, revision = revision + 1
        WHERE id = ? AND workout_id = ?`,
        index + 1,
        id,
        workoutId,
      );
    }
    await db.runAsync(
      `UPDATE workouts
      SET revision = revision + 1
      WHERE id = ?`,
      workoutId,
    );
  });
}
