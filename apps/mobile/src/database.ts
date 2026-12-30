import type { SQLiteDatabase } from "expo-sqlite";
import * as Crypto from "expo-crypto";

export type Workout = {
  id: string;
  name: string;
  started_at: string;
  created_at: string;
  revision: number;
};

export async function setUpDatabase(db: SQLiteDatabase): Promise<void> {
  await db.execAsync(`
    CREATE TABLE IF NOT EXISTS workouts (
      id TEXT PRIMARY KEY NOT NULL,
      name TEXT NOT NULL,
      started_at TEXT NOT NULL,
      created_at TEXT NOT NULL,
      revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0)
    )
  `);

}

export async function addWorkout(db: SQLiteDatabase, name: string): Promise<void> {
  const now = new Date().toISOString();
  await db.runAsync(
    `INSERT INTO workouts (id, name, started_at, created_at) VALUES (?, ?, ?, ?)`,
    Crypto.randomUUID(), name, now, now,
  );

}

export async function listWorkouts(db: SQLiteDatabase): Promise<Workout[]> {
  return db.getAllAsync<Workout>(`SELECT * FROM workouts ORDER BY started_at DESC`);
}
