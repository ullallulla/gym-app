import type { WorkoutExercise } from "./workoutExercises";
import type { WorkoutSet } from "./workoutSets";

type ExerciseBlockProps = {
  exercise: WorkoutExercise;
  sets: WorkoutSet[];
  isEditDisabled: boolean;
  onEdit: (workoutSet: WorkoutSet) => void;
};

export function ExerciseBlock({ exercise, sets, isEditDisabled, onEdit }: ExerciseBlockProps) {
  return (
    <section>
      <h3>{exercise.exercise_name}</h3>
      {sets.length === 0 ? (
        <p>No sets yet.</p>
      ) : (
        <ul>
          {sets.map((set, index) => (
            <li key={set.id}>
              Set {index + 1}: {set.reps ?? "–"} reps × {set.weight_kg ?? "–"} kg
              {set.completed_at !== null && " (done)"}{" "}
              <button type="button" disabled={isEditDisabled} onClick={() => onEdit(set)}>
                Edit
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
