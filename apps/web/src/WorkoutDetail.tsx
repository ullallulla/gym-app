import { AddExerciseForm } from "./AddExerciseForm";
import { ExerciseBlock } from "./ExerciseBlock";
import { RenameWorkoutForm } from "./RenameWorkoutForm";
import type { WorkoutDetailState } from "./useWorkoutDetail";

type WorkoutDetailProps = {
  detail: WorkoutDetailState;
  onRenameWorkout: (name: string) => void;
  onDeleteWorkout: () => void;
};

export function WorkoutDetail({ detail, onRenameWorkout, onDeleteWorkout }: WorkoutDetailProps) {
  const {
    detailStatus,
    renameWorkoutStatus,
    deleteWorkoutStatus,
    isDeletingWorkout,
    selectedWorkout,
    workoutExercises,
    workoutSets,
    isUpdatingSet,
    isReloadingSet,
    isDeletingSet,
    isDeletingExercise,
    handleEditButton,
    exerciseStatus,
    exerciseLibrary,
    addExerciseStatus,
    handleAddExercise,
    handleMoveExercise,
    handleDeleteExercise,
    createExerciseStatus,
    handleCreateExercise,
    renameExerciseStatus,
    handleRenameExercise,
    handleAddSet,
    handleToggleSetCompleted,
    handleDeleteSet,
    updateSetStatus,
    editingSet,
    handleUpdateWorkoutSet,
    editReps,
    setEditReps,
    editWeightKg,
    setEditWeightKg,
    hasSetConflict,
    handleReloadWorkoutSet,
    handleCancelEdit,
    isBusy,
  } = detail;

  const isSetCompleted = editingSet !== null && editingSet.completed_at !== null;

  return (
    <>
      <p>{detailStatus}</p>
      {selectedWorkout ? (
        <section>
          <h2>{selectedWorkout.name}</h2>
          <RenameWorkoutForm
            key={selectedWorkout.id}
            workout={selectedWorkout}
            isBusy={isBusy}
            status={renameWorkoutStatus}
            onRename={onRenameWorkout}
          />
          <button
            type="button"
            disabled={isBusy || editingSet !== null}
            onClick={() => {
              if (
                window.confirm(`Delete ${selectedWorkout.name} and all of its exercises and sets?`)
              ) {
                onDeleteWorkout();
              }
            }}
          >
            Delete workout
          </button>
          {deleteWorkoutStatus && <p>{deleteWorkoutStatus}</p>}
          <p>Started: {new Date(selectedWorkout.started_at).toLocaleString()}</p>
          {workoutExercises.length === 0 && <p>No exercises yet.</p>}
          {workoutExercises.map((exercise, index) => (
            <ExerciseBlock
              key={exercise.id}
              exercise={exercise}
              sets={workoutSets.filter((set) => set.workout_exercise_id === exercise.id)}
              isFirst={index === 0}
              isLast={index === workoutExercises.length - 1}
              onMove={(direction) => void handleMoveExercise(exercise.id, direction)}
              onDeleteExercise={() => void handleDeleteExercise(exercise)}
              isEditDisabled={
                isUpdatingSet ||
                isReloadingSet ||
                isDeletingSet ||
                isDeletingExercise ||
                isDeletingWorkout
              }
              onEdit={handleEditButton}
              isBusy={isBusy}
              editingSetId={editingSet?.id ?? null}
              status={exerciseStatus?.exerciseId === exercise.id ? exerciseStatus.message : ""}
              onToggleCompleted={(set) => void handleToggleSetCompleted(set)}
              onDelete={(set) => void handleDeleteSet(set)}
              onAddSet={() => void handleAddSet(exercise.id)}
            />
          ))}
          <AddExerciseForm
            library={exerciseLibrary}
            isBusy={isBusy}
            status={addExerciseStatus}
            onAdd={(choice) => void handleAddExercise(choice)}
            createStatus={createExerciseStatus}
            onCreate={handleCreateExercise}
            renameStatus={renameExerciseStatus}
            onRename={(exercise, name) => void handleRenameExercise(exercise, name)}
          />
          <p>{updateSetStatus}</p>
          {editingSet && (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void handleUpdateWorkoutSet();
              }}
            >
              <p>
                Editing: <label htmlFor="edit-reps">Reps</label>
                <input
                  id="edit-reps"
                  type="number"
                  required={isSetCompleted}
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
                  required={isSetCompleted}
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
        </section>
      ) : (
        <p>Select a workout</p>
      )}
    </>
  );
}
