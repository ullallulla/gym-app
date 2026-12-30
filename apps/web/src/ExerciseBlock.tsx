import type { WorkoutExercise } from "./workoutExercises";
import type { WorkoutSet } from "./workoutSets";

type ExerciseBlockProps = {
  exercise: WorkoutExercise;
  sets: WorkoutSet[];
  isFirst: boolean;
  isLast: boolean;
  onMove: (direction: "up" | "down") => void;
  onDeleteExercise: () => void;
  isEditDisabled: boolean;
  onEdit: (workoutSet: WorkoutSet) => void;
  isBusy: boolean;
  editingSetId: string | null;
  status: string;
  onToggleCompleted: (workoutSet: WorkoutSet) => void;
  onDelete: (workoutSet: WorkoutSet) => void;
  onAddSet: () => void;
};

export function ExerciseBlock({
  exercise,
  sets,
  isFirst,
  isLast,
  onMove,
  onDeleteExercise,
  isEditDisabled,
  onEdit,
  isBusy,
  editingSetId,
  status,
  onToggleCompleted,
  onDelete,
  onAddSet,
}: ExerciseBlockProps) {
  return (
    <section>
      <h3>{exercise.exercise_name}</h3>
      <button type="button" disabled={isBusy || isFirst} onClick={() => onMove("up")}>
        Move up
      </button>{" "}
      <button type="button" disabled={isBusy || isLast} onClick={() => onMove("down")}>
        Move down
      </button>{" "}
      <button
        type="button"
        disabled={isBusy || sets.some((set) => set.id === editingSetId)}
        onClick={() => {
          const setCount = sets.length === 1 ? "1 set" : `${sets.length} sets`;
          if (window.confirm(`Delete ${exercise.exercise_name} and its ${setCount}?`)) {
            onDeleteExercise();
          }
        }}
      >
        Delete exercise
      </button>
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
              </button>{" "}
              <button
                type="button"
                disabled={isBusy || set.id === editingSetId}
                onClick={() => {
                  if (window.confirm(`Delete set ${index + 1}?`)) {
                    onDelete(set);
                  }
                }}
              >
                Delete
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
