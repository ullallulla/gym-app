import { expect, test, vi } from "vite-plus/test";
import { createBackup } from "./backup";
import { openWorkout } from "./testDatabase";
import { addWorkoutSet, createCustomExercise, listWorkoutExercises } from "./workoutDetail";

vi.mock("expo-crypto", () => ({ randomUUID: () => crypto.randomUUID() }));

test("a backup keeps the links between workouts, exercises, and sets", async () => {
  const { db, workout } = await openWorkout();
  const [exercise] = await listWorkoutExercises(db, workout.id);
  await addWorkoutSet(db, exercise.id);
  const backup = await createBackup(db);
  expect(backup.workout_sets[0].workout_exercise_id).toBe(exercise.id);
  expect(backup.workouts).toHaveLength(1);
  expect(backup.workout_exercises).toHaveLength(1);
  expect(backup.workout_sets).toHaveLength(1);
  expect(backup.workout_exercises[0].workout_id).toBe(workout.id);
});

test("a backup includes archived custom exercises", async () => {
  const { raw, db } = await openWorkout();
  const curl = await createCustomExercise(db, "Cable Curl");
  const archivedAt = "2027-01-01T12:00:00.000Z";
  raw.prepare("UPDATE custom_exercises SET archived_at = ? WHERE id = ?").run(archivedAt, curl.id);

  const backup = await createBackup(db);
  expect(backup.custom_exercises).toHaveLength(1);
  expect(backup.custom_exercises[0]).toMatchObject({
    id: curl.id,
    name: "Cable Curl",
    archived_at: archivedAt,
  });
});

test("a backup sorts every table by id", async () => {
  const { raw, db } = await openWorkout();
  raw.exec(`
    DELETE FROM workout_exercises;
    DELETE FROM workouts;
    INSERT INTO custom_exercises (id, name, created_at) VALUES ('c2', 'Curl', ''), ('c1', 'Row', '');
    INSERT INTO workouts (id, name, started_at, created_at)
      VALUES ('w2', 'Pull day', '', ''), ('w1', 'Push day', '', '');
    INSERT INTO workout_exercises (id, workout_id, custom_exercise_id, position, created_at)
      VALUES ('e2', 'w1', 'c1', 1, ''), ('e1', 'w1', 'c2', 2, '');
    INSERT INTO workout_sets (id, workout_exercise_id, position, created_at)
      VALUES ('s2', 'e1', 1, ''), ('s1', 'e1', 2, '');
  `);

  const backup = await createBackup(db);
  expect(backup.custom_exercises.map((row) => row.id)).toEqual(["c1", "c2"]);
  expect(backup.workouts.map((row) => row.id)).toEqual(["w1", "w2"]);
  expect(backup.workout_exercises.map((row) => row.id)).toEqual(["e1", "e2"]);
  expect(backup.workout_sets.map((row) => row.id)).toEqual(["s1", "s2"]);
});
