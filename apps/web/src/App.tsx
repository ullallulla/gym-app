import { useState } from "react";
import { checkApiHealth, fetchWorkouts, type Workout } from "./workouts";
import { CreateWorkoutForm } from "./CreateWorkoutForm";
import { useWorkoutDetail } from "./useWorkoutDetail";
import { WorkoutDetail } from "./WorkoutDetail";

function App() {
  const [apiStatus, setApiStatus] = useState("Not checked");
  const [workouts, setWorkouts] = useState<Workout[]>([]);
  const [workoutStatus, setWorkoutStatus] = useState("Not loaded");
  const detail = useWorkoutDetail();

  async function checkApi() {
    setApiStatus("Checking...");
    try {
      const status = await checkApiHealth();
      setApiStatus(status);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setApiStatus(`Error: ${message}`);
    }
  }

  async function loadWorkouts() {
    setWorkoutStatus("Loading...");
    try {
      const workouts = await fetchWorkouts();
      setWorkouts(workouts);
      setWorkoutStatus("Loaded");
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setWorkoutStatus(`Error: ${message}`);
    }
  }

  async function renameWorkout(name: string) {
    const latest = await detail.handleRenameWorkout(name);
    if (latest) {
      setWorkouts((currentWorkouts) =>
        currentWorkouts.map((workout) => (workout.id === latest.id ? latest : workout)),
      );
    }
  }

  async function deleteSelectedWorkout() {
    const deletedId = await detail.handleDeleteWorkout();
    if (deletedId) {
      setWorkouts((currentWorkouts) =>
        currentWorkouts.filter((workout) => workout.id !== deletedId),
      );
    }
  }

  return (
    <>
      <h1>Gym app</h1>
      <button onClick={checkApi}>Check API</button>
      <p>{apiStatus}</p>

      <button onClick={loadWorkouts}>Load workouts</button>
      <p>{workoutStatus}</p>

      <ul>
        {workouts.map((workout) => (
          <li key={workout.id}>
            <button
              type="button"
              disabled={detail.isBusy}
              onClick={() => void detail.loadWorkout(workout.id)}
            >
              {workout.name}
            </button>
          </li>
        ))}
      </ul>
      <WorkoutDetail
        detail={detail}
        onRenameWorkout={(name) => void renameWorkout(name)}
        onDeleteWorkout={() => void deleteSelectedWorkout()}
      />
      <CreateWorkoutForm onCreated={loadWorkouts} />
    </>
  );
}

export default App;
