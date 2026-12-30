import { useState } from "react";
import type { Workout } from "./workouts";

type RenameWorkoutFormProps = {
  workout: Workout;
  isBusy: boolean;
  status: string;
  onRename: (name: string) => void;
};

export function RenameWorkoutForm({ workout, isBusy, status, onRename }: RenameWorkoutFormProps) {
  const [name, setName] = useState(workout.name);
  const trimmedName = name.trim();

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        onRename(trimmedName);
      }}
    >
      <label htmlFor="rename-workout">Workout name</label>{" "}
      <input
        id="rename-workout"
        type="text"
        required
        disabled={isBusy}
        value={name}
        onChange={(event) => setName(event.target.value)}
      />{" "}
      <button type="submit" disabled={isBusy || trimmedName === "" || trimmedName === workout.name}>
        Rename
      </button>
      {status && <p>{status}</p>}
    </form>
  );
}
