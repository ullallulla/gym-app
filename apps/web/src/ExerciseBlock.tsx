import type { WorkoutExercise } from "./workoutExercises";
import type { WorkoutSet } from "./workoutSets";

type ExerciseBlockProps = {
  exercise: WorkoutExercise;
  sets: WorkoutSet[];
  isEditDisabled: boolean;
  onEdit: (workoutSet: WorkoutSet) => void;
  isBusy: boolean;
  editingSetId: string | null;
  status: string;
  onToggleCompleted: (workoutSet: WorkoutSet) => void;
  onAddSet: () => void;
};

export function ExerciseBlock({
  exercise,
  sets,
  isEditDisabled,
  onEdit,
  isBusy,
  editingSetId,
  status,
  onToggleCompleted,
  onAddSet,
}: ExerciseBlockProps) {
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
              <label>
                <input
                  type="checkbox"
                  checked={set.completed_at !== null}
                  disabled={
                    isBusy || set.id === editingSetId || set.reps === null || set.weight_kg === null
                  }
                  onChange={() => onToggleCompleted(set)}
                />
                Done
              </label>{" "}
              <button type="button" disabled={isEditDisabled} onClick={() => onEdit(set)}>
                Edit
              </button>
            </li>
          ))}
        </ul>
      )}
      <button type="button" disabled={isBusy} onClick={onAddSet}>
        Add set
      </button>
      {status && <p>{status}</p>}
    </section>
  );
}
