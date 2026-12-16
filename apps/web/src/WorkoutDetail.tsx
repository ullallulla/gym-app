import type { WorkoutDetailState } from "./useWorkoutDetail";

export function WorkoutDetail({ detail }: { detail: WorkoutDetailState }) {
  const {
    detailStatus,
    selectedWorkout,
    workoutSets,
    isUpdatingSet,
    isReloadingSet,
    handleEditButton,
    updateSetStatus,
    editingSet,
    handleUpdateWorkoutSet,
    editExerciseName,
    setEditExerciseName,
    editReps,
    setEditReps,
    editWeightKg,
    setEditWeightKg,
    hasSetConflict,
    isCreatingSet,
    handleReloadWorkoutSet,
    createSetStatus,
    handleCreateWorkoutSet,
    exerciseName,
    setExerciseName,
    setReps,
    reps,
    weightKg,
    setWeightKg,
    handleCancelEdit,
    isBusy,
  } = detail;

  return (
    <>
      <p>{detailStatus}</p>
      {selectedWorkout ? (
        <section>
          <h2>{selectedWorkout.name}</h2>
          <p>Started: {new Date(selectedWorkout.started_at).toLocaleString()}</p>
          <p>Sets: {workoutSets.length}</p>
          {workoutSets.length > 0 ? (
            <ul>
              {workoutSets.map((workoutSet) => (
                <li key={workoutSet.id}>
                  <button
                    type="button"
                    disabled={isUpdatingSet || isReloadingSet}
                    onClick={() => handleEditButton(workoutSet)}
                  >
                    Edit
                  </button>
                  {workoutSet.exercise_name}: {workoutSet.reps} reps * {workoutSet.weight_kg} kg.
                </li>
              ))}
            </ul>
          ) : (
            <p>No sets logged yet.</p>
          )}
          <p>{updateSetStatus}</p>
          {editingSet && (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void handleUpdateWorkoutSet();
              }}
            >
              <p>
                Editing: <label htmlFor="edit-exercise">Exercise</label>
                <input
                  id="edit-exercise"
                  type="text"
                  required
                  disabled={isUpdatingSet}
                  value={editExerciseName}
                  onChange={(event) => setEditExerciseName(event.target.value)}
                />{" "}
                — <label htmlFor="edit-reps">Reps</label>
                <input
                  id="edit-reps"
                  type="number"
                  required
                  disabled={isUpdatingSet}
                  min="1"
                  step="1"
                  value={editReps}
                  onChange={(event) => setEditReps(event.target.value)}
                />{" "}
                reps ×<label htmlFor="edit-weight">Weight</label>
                <input
                  id="edit-weight"
                  type="number"
                  required
                  disabled={isUpdatingSet}
                  min="0"
                  step="any"
                  value={editWeightKg}
                  onChange={(event) => setEditWeightKg(event.target.value)}
                />{" "}
                kg
              </p>
              <button
                type="button"
                disabled={isUpdatingSet || isReloadingSet}
                onClick={handleCancelEdit}
              >
                Cancel
              </button>
              <button type="submit" disabled={isUpdatingSet || hasSetConflict || isReloadingSet}>
                Save
              </button>
              {hasSetConflict && (
                <button
                  type="button"
                  disabled={isBusy}
                  onClick={() => void handleReloadWorkoutSet()}
                >
                  Reload latest
                </button>
              )}
            </form>
          )}
          <p>{createSetStatus}</p>
          <form
            onSubmit={(event) => {
              event.preventDefault();
              void handleCreateWorkoutSet();
            }}
          >
            <label htmlFor="set-exercise">Exercise</label>
            <input
              id="set-exercise"
              required
              disabled={isCreatingSet || isReloadingSet}
              type="text"
              value={exerciseName}
              onChange={(event) => setExerciseName(event.target.value)}
            />
            <label htmlFor="set-reps">Reps</label>
            <input
              id="set-reps"
              required
              disabled={isCreatingSet || isReloadingSet}
              type="number"
              value={reps}
              min="1"
              step="1"
              onChange={(event) => setReps(event.target.value)}
            />
            <label htmlFor="set-weight">Weight</label>
            <input
              id="set-weight"
              required
              disabled={isCreatingSet || isReloadingSet}
              type="number"
              min="0"
              step="any"
              value={weightKg}
              onChange={(event) => setWeightKg(event.target.value)}
            />
            <button type="submit" disabled={isCreatingSet || isReloadingSet}>
              Add set
            </button>
          </form>
        </section>
      ) : (
        <p>Select a workout</p>
      )}
    </>
  );
}
