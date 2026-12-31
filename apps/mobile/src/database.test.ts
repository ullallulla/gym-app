import { DatabaseSync, type SQLInputValue } from "node:sqlite";
import type { SQLiteDatabase } from "expo-sqlite";
import { expect, test, vi } from "vite-plus/test";
import { addWorkout, listWorkouts, setUpDatabase } from "./database";
import { parseReps, parseWeight } from "./numbers";
import {
  addWorkoutExercise,
  addWorkoutSet,
  createCustomExercise,
  deleteWorkout,
  deleteWorkoutExercise,
  deleteWorkoutSet,
  listExerciseChoices,
  listWorkoutExercises,
  renameWorkout,
  reorderWorkoutExercises,
  updateWorkoutSet,
} from "./workoutDetail";

vi.mock("expo-crypto", () => ({ randomUUID: () => crypto.randomUUID() }));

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

async function openWorkout() {
  const { raw, db } = openDatabase();
  await setUpDatabase(db);
  await addWorkout(db, "Push day");
  const [workout] = await listWorkouts(db);
  const bench = (await listExerciseChoices(db)).find((choice) => choice.name === "Bench Press")!;
  await addWorkoutExercise(db, workout.id, bench);
  return { raw, db, workout, bench };
}

test("setting up twice keeps the data and turns on foreign keys", async () => {
  const { raw, db, workout } = await openWorkout();
  await setUpDatabase(db);
  expect(await listWorkouts(db)).toHaveLength(1);
  expect(await listExerciseChoices(db)).toHaveLength(3);
  expect(() => raw.prepare("DELETE FROM workouts WHERE id = ?").run(workout.id)).toThrow(
    /FOREIGN KEY/,
  );
});

test("a new set copies the previous values but starts unchecked", async () => {
  const { db, workout } = await openWorkout();
  const [exercise] = await listWorkoutExercises(db, workout.id);
  await addWorkoutSet(db, exercise.id);
  const [first] = (await listWorkoutExercises(db, workout.id))[0].sets;
  expect(first).toMatchObject({ reps: null, weight_kg: null, completed_at: null, position: 1 });

  await updateWorkoutSet(db, first, {
    reps: 8,
    weight_kg: 62.5,
    completed_at: "2026-12-30T19:00:00.000Z",
  });
  await addWorkoutSet(db, exercise.id);
  const [saved] = await listWorkoutExercises(db, workout.id);
  expect(saved.sets[0]).toMatchObject({ reps: 8, weight_kg: 62.5, revision: 2 });
  expect(saved.sets[1]).toMatchObject({
    reps: 8,
    weight_kg: 62.5,
    completed_at: null,
    position: 2,
    revision: 1,
  });
  expect(saved.revision).toBe(4);
  expect((await listWorkouts(db))[0].revision).toBe(2);
});

test("a rejected change leaves everything as it was", async () => {
  const { db, workout } = await openWorkout();
  const [exercise] = await listWorkoutExercises(db, workout.id);
  await addWorkoutSet(db, exercise.id);
  const before = await listWorkoutExercises(db, workout.id);
  await expect(
    updateWorkoutSet(db, before[0].sets[0], {
      reps: null,
      weight_kg: null,
      completed_at: "2026-12-30T19:00:00.000Z",
    }),
  ).rejects.toThrow(/CHECK/);
  expect(await listWorkoutExercises(db, workout.id)).toEqual(before);

  await deleteWorkoutSet(db, before[0].sets[0]);
  expect((await listWorkoutExercises(db, workout.id))[0]).toMatchObject({ sets: [], revision: 3 });
});

test("writes started together run one after another", async () => {
  const { db, workout } = await openWorkout();
  const [exercise] = await listWorkoutExercises(db, workout.id);
  await Promise.all([1, 2, 3].map(() => addWorkoutSet(db, exercise.id)));
  const [saved] = await listWorkoutExercises(db, workout.id);
  expect(saved.sets.map((set) => set.position)).toEqual([1, 2, 3]);
});

test("deleting a workout removes only its own exercises and sets", async () => {
  const { db, workout, bench } = await openWorkout();
  await addWorkout(db, "Pull day");
  const other = (await listWorkouts(db)).find((item) => item.id !== workout.id)!;
  await addWorkoutExercise(db, other.id, bench);
  for (const id of [workout.id, other.id]) {
    await addWorkoutSet(db, (await listWorkoutExercises(db, id))[0].id);
  }

  await deleteWorkout(db, workout.id);

  expect(await listWorkouts(db)).toEqual([expect.objectContaining({ id: other.id })]);
  expect(await listWorkoutExercises(db, workout.id)).toEqual([]);
  expect((await listWorkoutExercises(db, other.id))[0].sets).toHaveLength(1);
});

async function openWorkoutWithTwoExercises() {
  const opened = await openWorkout();
  const { db, workout } = opened;
  const deadlift = (await listExerciseChoices(db)).find((choice) => choice.name === "Deadlift")!;
  await addWorkoutExercise(db, workout.id, deadlift);
  for (const exercise of await listWorkoutExercises(db, workout.id)) {
    await addWorkoutSet(db, exercise.id);
  }
  return opened;
}

test("deleting an exercise removes only its own sets", async () => {
  const { raw, db, workout } = await openWorkoutWithTwoExercises();
  const [first, second] = await listWorkoutExercises(db, workout.id);

  await deleteWorkoutExercise(db, workout.id, first.id);

  expect(await listWorkoutExercises(db, workout.id)).toEqual([second]);
  expect(raw.prepare("SELECT id FROM workout_sets").all()).toHaveLength(1);
  expect((await listWorkouts(db))[0].revision).toBe(4);
});

test("a failed exercise deletion keeps its sets", async () => {
  const { raw, db, workout } = await openWorkoutWithTwoExercises();
  const before = await listWorkoutExercises(db, workout.id);
  raw.exec(`CREATE TRIGGER fail_revision BEFORE UPDATE ON workouts
    BEGIN SELECT RAISE(ABORT, 'planned failure'); END`);

  await expect(deleteWorkoutExercise(db, workout.id, before[0].id)).rejects.toThrow(
    /planned failure/,
  );

  expect(await listWorkoutExercises(db, workout.id)).toEqual(before);
});

test("renaming a workout trims the name and rejects bad requests", async () => {
  const { db, workout } = await openWorkout();
  await addWorkout(db, "Pull day");
  const other = (await listWorkouts(db)).find((item) => item.id !== workout.id)!;

  await renameWorkout(db, workout.id, "  Heavy push ");
  const renamed = await listWorkouts(db);
  expect(renamed.find((item) => item.id === workout.id)).toMatchObject({
    name: "Heavy push",
    revision: 3,
  });
  expect(renamed.find((item) => item.id === other.id)).toEqual(other);

  await expect(renameWorkout(db, workout.id, "   ")).rejects.toThrow(/Enter a workout name/);
  await expect(renameWorkout(db, "missing", "Legs")).rejects.toThrow(/no longer exists/);
  expect(await listWorkouts(db)).toEqual(renamed);
});

test("reordering exercises renumbers them and keeps their sets", async () => {
  const { db, workout, bench } = await openWorkoutWithTwoExercises();
  await addWorkoutExercise(db, workout.id, bench);
  const [removed, second, third] = await listWorkoutExercises(db, workout.id);
  await deleteWorkoutExercise(db, workout.id, removed.id);
  const { revision } = (await listWorkouts(db))[0];

  await reorderWorkoutExercises(db, workout.id, [third.id, second.id]);

  expect(await listWorkoutExercises(db, workout.id)).toEqual([
    { ...third, position: 1, revision: third.revision + 1 },
    { ...second, position: 2, revision: second.revision + 1 },
  ]);
  expect((await listWorkouts(db))[0].revision).toBe(revision + 1);
});

test("a rejected or failed reorder changes nothing", async () => {
  const { raw, db, workout } = await openWorkoutWithTwoExercises();
  const before = await listWorkoutExercises(db, workout.id);
  const [a, b] = before.map((exercise) => exercise.id);

  for (const ids of [[], [a], [a, a], [a, "missing"], [a, b, a]]) {
    await expect(reorderWorkoutExercises(db, workout.id, ids)).rejects.toThrow(/have changed/);
  }
  raw.exec(`CREATE TRIGGER fail_revision BEFORE UPDATE ON workouts
    BEGIN SELECT RAISE(ABORT, 'planned failure'); END`);
  await expect(reorderWorkoutExercises(db, workout.id, [b, a])).rejects.toThrow(/planned failure/);

  expect(await listWorkoutExercises(db, workout.id)).toEqual(before);
});

test("custom exercise names are unique without regard to case", async () => {
  const { db, workout } = await openWorkout();
  const custom = await createCustomExercise(db, " Ylätalja ");
  await expect(createCustomExercise(db, "YLÄTALJA")).rejects.toThrow(/already have/);
  await addWorkoutExercise(db, workout.id, custom);
  const names = (await listWorkoutExercises(db, workout.id)).map((block) => block.exercise_name);
  expect(names).toEqual(["Bench Press", "Ylätalja"]);
});

test("numbers accept a decimal comma and reject invalid text", () => {
  expect(["62,5", "62.5", "0", "", "abc", "-1"].map(parseWeight)).toEqual([
    62.5,
    62.5,
    0,
    null,
    undefined,
    undefined,
  ]);
  expect(["8", "0", "", "2.5"].map(parseReps)).toEqual([8, undefined, null, undefined]);
});
