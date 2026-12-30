import type { SQLiteDatabase } from "expo-sqlite";
import * as Crypto from "expo-crypto";

export type Workout = {
  id: string;
  name: string;
  started_at: string;
  created_at: string;
  revision: number;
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
];

export async function setUpDatabase(db: SQLiteDatabase): Promise<void> {
  const row = await db.getFirstAsync<{ user_version: number }>("PRAGMA user_version");
  const currentVersion = row?.user_version ?? 0;

  for (let version = currentVersion; version < migrations.length; version++) {
    await db.withTransactionAsync(async () => {
      await db.execAsync(migrations[version]);
      await db.execAsync(`PRAGMA user_version = ${version + 1}`);
    });
  }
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
