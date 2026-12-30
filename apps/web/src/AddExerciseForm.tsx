import { useState } from "react";
import { CreateExerciseForm } from "./CreateExerciseForm";
import type { CustomExercise, ExerciseChoice, ExerciseLibrary } from "./exercises";

type AddExerciseFormProps = {
  library: ExerciseLibrary;
  isBusy: boolean;
  status: string;
  onAdd: (choice: ExerciseChoice) => void;
  createStatus: string;
  onCreate: (name: string) => Promise<CustomExercise | null>;
};

export function AddExerciseForm({
  library,
  isBusy,
  status,
  onAdd,
  createStatus,
  onCreate,
}: AddExerciseFormProps) {
  const [selectedId, setSelectedId] = useState("");

  function handleSubmit() {
    const isCustom = library.custom.some((exercise) => exercise.id === selectedId);
    onAdd({ kind: isCustom ? "custom" : "preset", id: selectedId });
  }

  return (
    <>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          handleSubmit();
        }}
      >
        <label htmlFor="add-exercise">Exercise</label>{" "}
        <select
          id="add-exercise"
          required
          disabled={isBusy}
          value={selectedId}
          onChange={(event) => setSelectedId(event.target.value)}
        >
          <option value="">Choose an exercise</option>
          <optgroup label="Presets">
            {library.presets.map((exercise) => (
              <option key={exercise.id} value={exercise.id}>
                {exercise.name}
              </option>
            ))}
          </optgroup>
          {library.custom.length > 0 && (
            <optgroup label="My exercises">
              {library.custom.map((exercise) => (
                <option key={exercise.id} value={exercise.id}>
                  {exercise.name}
                </option>
              ))}
            </optgroup>
          )}
        </select>{" "}
        <button type="submit" disabled={isBusy}>
          Add exercise
        </button>
        {status && <p>{status}</p>}
      </form>
      <CreateExerciseForm
        isBusy={isBusy}
        status={createStatus}
        onCreate={onCreate}
        onCreated={(exercise) => setSelectedId(exercise.id)}
      />
    </>
  );
}
