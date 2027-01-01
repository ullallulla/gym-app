import type { SQLiteDatabase } from "expo-sqlite";
import * as Crypto from "expo-crypto";

export type Workout = {
  id: string;
  name: string;
  started_at: string;
  created_at: string;
  revision: number;
};

export type CustomExercise = {
  id: string;
  name: string;
  created_at: string;
  archived_at: string | null;
  revision: number;
};

export type WorkoutExerciseRow = {
  id: string;
  workout_id: string;
  preset_exercise_id: string | null;
  custom_exercise_id: string | null;
  position: number;
  revision: number;
  created_at: string;
};

const migrations = [
  `CREATE TABLE IF NOT EXISTS workouts (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    started_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0)
  )`,
  `CREATE TABLE preset_exercises (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL
  )`,
  `INSERT INTO preset_exercises (id, name) VALUES
      ('9ab893ec-9955-40bb-aa83-e8bfb587b53f', 'Bench Press'),
      ('293a9d70-04b1-4e97-9524-660ac9480990', 'Barbell Squat'),
      ('01de769b-c32a-4e31-8a49-3d66d1fd53fc', 'Deadlift');`,
  `CREATE TABLE custom_exercises (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    created_at TEXT NOT NULL,
    archived_at TEXT,
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0)
  );

  CREATE TABLE workout_exercises (
    id TEXT PRIMARY KEY NOT NULL,
    workout_id TEXT NOT NULL REFERENCES workouts (id),
    preset_exercise_id TEXT REFERENCES preset_exercises (id),
    custom_exercise_id TEXT REFERENCES custom_exercises (id),
    position INTEGER NOT NULL CHECK (position > 0),
    created_at TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    CHECK ((preset_exercise_id IS NULL) <> (custom_exercise_id IS NULL))
  );

  CREATE INDEX workout_exercises_order_idx
    ON workout_exercises (workout_id, position, id);

  CREATE TABLE workout_sets (
    id TEXT PRIMARY KEY NOT NULL,
    workout_exercise_id TEXT NOT NULL REFERENCES workout_exercises (id),
    position INTEGER NOT NULL CHECK (position > 0),
    reps INTEGER CHECK (reps > 0),
    weight_kg REAL CHECK (weight_kg >= 0),
    completed_at TEXT,
    created_at TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    CHECK (completed_at IS NULL OR (reps IS NOT NULL AND weight_kg IS NOT NULL))
  );

  CREATE INDEX workout_sets_order_idx
    ON workout_sets (workout_exercise_id, position, id);`,
];

export async function setUpDatabase(db: SQLiteDatabase): Promise<void> {
  await db.execAsync("PRAGMA foreign_keys = ON");

  const row = await db.getFirstAsync<{ user_version: number }>("PRAGMA user_version");
  const currentVersion = row?.user_version ?? 0;

  for (let version = currentVersion; version < migrations.length; version++) {
    await db.withTransactionAsync(async () => {
      await db.execAsync(migrations[version]);
      await db.execAsync(`PRAGMA user_version = ${version + 1}`);
    });
  }
}

let lastWrite: Promise<unknown> = Promise.resolve();

export function writeInTransaction(db: SQLiteDatabase, task: () => Promise<void>): Promise<void> {
  const write = lastWrite.then(() => db.withTransactionAsync(task));
  lastWrite = write.catch(() => undefined);
  return write;
}

export async function addWorkout(db: SQLiteDatabase, name: string): Promise<void> {
  const now = new Date().toISOString();
  await db.runAsync(
    `INSERT INTO workouts (id, name, started_at, created_at) VALUES (?, ?, ?, ?)`,
    Crypto.randomUUID(),
    name,
    now,
    now,
  );
}

export async function listWorkouts(db: SQLiteDatabase): Promise<Workout[]> {
  return db.getAllAsync<Workout>(`SELECT * FROM workouts ORDER BY started_at DESC`);
}
