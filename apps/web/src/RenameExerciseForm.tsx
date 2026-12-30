import { useState } from "react";
import type { CustomExercise } from "./exercises";

type RenameExerciseFormProps = {
  exercise: CustomExercise;
  isBusy: boolean;
  status: string;
  onRename: (exercise: CustomExercise, name: string) => void;
};

export function RenameExerciseForm({
  exercise,
  isBusy,
  status,
  onRename,
}: RenameExerciseFormProps) {
  const [name, setName] = useState(exercise.name);
  const trimmedName = name.trim();

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        onRename(exercise, trimmedName);
      }}
    >
      <label htmlFor="rename-exercise">Rename {exercise.name}</label>{" "}
      <input
        id="rename-exercise"
        type="text"
        required
        disabled={isBusy}
        value={name}
        onChange={(event) => setName(event.target.value)}
      />{" "}
      <button
        type="submit"
        disabled={isBusy || trimmedName === "" || trimmedName === exercise.name}
      >
        Rename
      </button>
      {status && <p>{status}</p>}
    </form>
  );
}
