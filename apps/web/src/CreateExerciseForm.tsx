import { useState } from "react";
import type { CustomExercise } from "./exercises";

type CreateExerciseFormProps = {
  isBusy: boolean;
  status: string;
  onCreate: (name: string) => Promise<CustomExercise | null>;
  onCreated: (exercise: CustomExercise) => void;
};

export function CreateExerciseForm({
  isBusy,
  status,
  onCreate,
  onCreated,
}: CreateExerciseFormProps) {
  const [name, setName] = useState("");

  async function handleSubmit() {
    const exercise = await onCreate(name.trim());
    if (exercise) {
      setName("");
      onCreated(exercise);
    }
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void handleSubmit();
      }}
    >
      <label htmlFor="create-exercise">New exercise</label>{" "}
      <input
        id="create-exercise"
        type="text"
        required
        disabled={isBusy}
        value={name}
        onChange={(event) => setName(event.target.value)}
      />{" "}
      <button type="submit" disabled={isBusy}>
        Create exercise
      </button>
      {status && <p>{status}</p>}
    </form>
  );
}
