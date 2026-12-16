import { useState } from "react";
import { createWorkout, generateUuid, type CreateWorkoutRequest } from "./workouts";
import { ApiError } from "./api";

type CreateWorkoutFormProps = {
  onCreated: () => Promise<void>;
};

export function CreateWorkoutForm({ onCreated }: CreateWorkoutFormProps) {
  const [workoutName, setWorkoutName] = useState("");
  const [createStatus, setCreateStatus] = useState("");
  const [isCreating, setIsCreating] = useState(false);
  const [pendingCreate, setPendingCreate] = useState<CreateWorkoutRequest | null>(null);

  async function handleCreateWorkout() {
    if (isCreating || workoutName.trim() === "") return;
    setIsCreating(true);
    setCreateStatus("Creating...");
    try {
      const request: CreateWorkoutRequest = pendingCreate ?? {
        id: generateUuid(),
        name: workoutName,
        started_at: new Date().toISOString(),
      };
      setPendingCreate(request);
      const workout = await createWorkout(request);
      setPendingCreate(null);
      setWorkoutName("");
      setCreateStatus(`Created ${workout.name}`);
      await onCreated();
    } catch (error) {
      if (
        error instanceof ApiError &&
        error.status >= 400 &&
        error.status < 500 &&
        error.status !== 408 &&
        error.status !== 429
      ) {
        setPendingCreate(null);
      }
      const message = error instanceof Error ? error.message : "Unknown error";
      setCreateStatus(`Error: ${message}`);
    } finally {
      setIsCreating(false);
    }
  }
  return (
    <>
      <label htmlFor="workout-name">Workout name</label>
      <p>{createStatus}</p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void handleCreateWorkout();
        }}
      >
        <input
          id="workout-name"
          disabled={isCreating}
          type="text"
          value={workoutName}
          onChange={(event) => {
            setWorkoutName(event.target.value);
            setPendingCreate(null);
          }}
        />
        <button type="submit" disabled={isCreating || workoutName.trim() === ""}>
          Create Workout
        </button>
      </form>
    </>
  );
}
