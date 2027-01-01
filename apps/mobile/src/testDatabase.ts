import { DatabaseSync, type SQLInputValue } from "node:sqlite";
import type { SQLiteDatabase } from "expo-sqlite";
import { addWorkout, listWorkouts, setUpDatabase } from "./database";
import { addWorkoutExercise, listExerciseChoices } from "./workoutDetail";

function openDatabase() {
  const raw = new DatabaseSync(":memory:", { enableForeignKeyConstraints: false });
  const db = {
    execAsync: async (sql: string) => raw.exec(sql),
    runAsync: async (sql: string, ...values: SQLInputValue[]) => raw.prepare(sql).run(...values),
    getAllAsync: async (sql: string, ...values: SQLInputValue[]) => raw.prepare(sql).all(...values),
    getFirstAsync: async (sql: string, ...values: SQLInputValue[]) =>
      raw.prepare(sql).get(...values) ?? null,
    withTransactionAsync: async (task: () => Promise<void>) => {
      raw.exec("BEGIN");
      try {
        await task();
        raw.exec("COMMIT");
      } catch (error) {
        raw.exec("ROLLBACK");
        throw error;
      }
    },
  } as unknown as SQLiteDatabase;
  return { raw, db };
}

export async function openWorkout() {
  const { raw, db } = openDatabase();
  await setUpDatabase(db);
  await addWorkout(db, "Push day");
  const [workout] = await listWorkouts(db);
  const bench = (await listExerciseChoices(db)).find((choice) => choice.name === "Bench Press")!;
  await addWorkoutExercise(db, workout.id, bench);
  return { raw, db, workout, bench };
}
