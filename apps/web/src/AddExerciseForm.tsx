import { useState } from "react";
import { CreateExerciseForm } from "./CreateExerciseForm";
import { RenameExerciseForm } from "./RenameExerciseForm";
import type { CustomExercise, ExerciseChoice, ExerciseLibrary } from "./exercises";

type AddExerciseFormProps = {
  library: ExerciseLibrary;
  isBusy: boolean;
  status: string;
  onAdd: (choice: ExerciseChoice) => void;
  createStatus: string;
  onCreate: (name: string) => Promise<CustomExercise | null>;
  renameStatus: { exerciseId: string; message: string } | null;
  onRename: (exercise: CustomExercise, name: string) => void;
};

export function AddExerciseForm({
  library,
  isBusy,
  status,
  onAdd,
  createStatus,
  onCreate,
  renameStatus,
  onRename,
}: AddExerciseFormProps) {
  const [selectedId, setSelectedId] = useState("");

  const selectedCustom = library.custom.find((exercise) => exercise.id === selectedId);

  function handleSubmit() {
    onAdd({ kind: selectedCustom ? "custom" : "preset", id: selectedId });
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
      {selectedCustom && (
        <RenameExerciseForm
          key={selectedCustom.id}
          exercise={selectedCustom}
          isBusy={isBusy}
          status={renameStatus?.exerciseId === selectedCustom.id ? renameStatus.message : ""}
          onRename={onRename}
        />
      )}
      <CreateExerciseForm
        isBusy={isBusy}
        status={createStatus}
        onCreate={onCreate}
        onCreated={(exercise) => setSelectedId(exercise.id)}
      />
    </>
  );
}
