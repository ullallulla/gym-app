import { useRef, useState } from "react";
import { deleteWorkout, fetchWorkout, generateUuid, updateWorkout, type Workout } from "./workouts";
import {
  createCustomExercise,
  fetchExerciseLibrary,
  updateCustomExercise,
  type CreateCustomExerciseRequest,
  type CustomExercise,
  type ExerciseChoice,
  type ExerciseLibrary,
} from "./exercises";
import {
  createWorkoutExercise,
  deleteWorkoutExercise,
  fetchWorkoutExercises,
  reorderWorkoutExercises,
  type CreateWorkoutExerciseRequest,
  type WorkoutExercise,
} from "./workoutExercises";
import {
  createWorkoutSet,
  deleteWorkoutSet,
  fetchWorkoutSets,
  updateWorkoutSet,
  type CreateWorkoutSetRequest,
  type WorkoutSet,
} from "./workoutSets";
import { ApiError } from "./api";

export type WorkoutDetailState = ReturnType<typeof useWorkoutDetail>;

type ExerciseStatus = { exerciseId: string; message: string };

function parseOptionalNumber(value: string): number | null {
  return value.trim() === "" ? null : Number(value);
}

export function useWorkoutDetail() {
  const [selectedWorkout, setSelectedWorkout] = useState<Workout | null>(null);
  const [detailStatus, setDetailStatus] = useState("");
  const [isLoadingDetail, setIsLoadingDetail] = useState(false);
  const [isRenamingWorkout, setIsRenamingWorkout] = useState(false);
  const [renameWorkoutStatus, setRenameWorkoutStatus] = useState("");
  const [isDeletingWorkout, setIsDeletingWorkout] = useState(false);
  const [deleteWorkoutStatus, setDeleteWorkoutStatus] = useState("");
  const [exerciseLibrary, setExerciseLibrary] = useState<ExerciseLibrary>({
    presets: [],
    custom: [],
  });
  const [workoutExercises, setWorkoutExercises] = useState<WorkoutExercise[]>([]);
  const [workoutSets, setWorkoutSets] = useState<WorkoutSet[]>([]);
  const [editingSet, setEditingSet] = useState<WorkoutSet | null>(null);
  const [editReps, setEditReps] = useState("");
  const [editWeightKg, setEditWeightKg] = useState("");
  const [isUpdatingSet, setIsUpdatingSet] = useState(false);
  const [updateSetStatus, setUpdateSetStatus] = useState("");
  const [hasSetConflict, setHasSetConflict] = useState(false);
  const [isReloadingSet, setIsReloadingSet] = useState(false);

  const [isAddingSet, setIsAddingSet] = useState(false);
  const [isTogglingSet, setIsTogglingSet] = useState(false);
  const [isDeletingSet, setIsDeletingSet] = useState(false);
  const [exerciseStatus, setExerciseStatus] = useState<ExerciseStatus | null>(null);
  const pendingSetRequests = useRef(new Map<string, CreateWorkoutSetRequest>());

  const [isAddingExercise, setIsAddingExercise] = useState(false);
  const [addExerciseStatus, setAddExerciseStatus] = useState("");
  const pendingExerciseRequests = useRef(new Map<string, CreateWorkoutExerciseRequest>());

  const [isRenamingExercise, setIsRenamingExercise] = useState(false);
  const [renameExerciseStatus, setRenameExerciseStatus] = useState<ExerciseStatus | null>(null);
  const [isMovingExercise, setIsMovingExercise] = useState(false);
  const [isDeletingExercise, setIsDeletingExercise] = useState(false);
  const [isCreatingExercise, setIsCreatingExercise] = useState(false);
  const [createExerciseStatus, setCreateExerciseStatus] = useState("");
  const pendingCustomExercises = useRef(new Map<string, CreateCustomExerciseRequest>());

  const isBusy =
    isLoadingDetail ||
    isRenamingWorkout ||
    isDeletingWorkout ||
    isUpdatingSet ||
    isReloadingSet ||
    isAddingSet ||
    isTogglingSet ||
    isDeletingSet ||
    isAddingExercise ||
    isCreatingExercise ||
    isMovingExercise ||
    isDeletingExercise ||
    isRenamingExercise;

  function bumpExerciseRevision(exerciseId: string) {
    setWorkoutExercises((currentExercises) =>
      currentExercises.map((exercise) =>
        exercise.id === exerciseId ? { ...exercise, revision: exercise.revision + 1 } : exercise,
      ),
    );
  }

  async function loadWorkout(id: string) {
    if (isBusy) {
      return;
    }

    setDetailStatus("Loading...");
    setIsLoadingDetail(true);
    setSelectedWorkout(null);
    setWorkoutExercises([]);
    setWorkoutSets([]);
    setExerciseStatus(null);
    setRenameWorkoutStatus("");
    setDeleteWorkoutStatus("");
    setAddExerciseStatus("");
    setCreateExerciseStatus("");
    setRenameExerciseStatus(null);
    setEditingSet(null);
    setUpdateSetStatus("");
    setHasSetConflict(false);

    try {
      const [workout, exercises, sets, library] = await Promise.all([
        fetchWorkout(id),
        fetchWorkoutExercises(id),
        fetchWorkoutSets(id),
        fetchExerciseLibrary(),
      ]);
      setSelectedWorkout(workout);
      setWorkoutExercises(exercises);
      setExerciseLibrary(library);
      setDetailStatus("Loaded");
      setWorkoutSets(sets);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setDetailStatus(`Error: ${message}`);
    } finally {
      setIsLoadingDetail(false);
    }
  }

  async function handleRenameWorkout(name: string): Promise<Workout | null> {
    if (!selectedWorkout || isBusy) {
      return null;
    }
    setIsRenamingWorkout(true);
    setRenameWorkoutStatus("Renaming...");

    try {
      const renamed = await updateWorkout(selectedWorkout.id, {
        name,
        expected_revision: selectedWorkout.revision,
      });
      setSelectedWorkout(renamed);
      setRenameWorkoutStatus("Workout renamed");
      return renamed;
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) {
        try {
          const [workout, exercises, sets] = await Promise.all([
            fetchWorkout(selectedWorkout.id),
            fetchWorkoutExercises(selectedWorkout.id),
            fetchWorkoutSets(selectedWorkout.id),
          ]);
          setSelectedWorkout(workout);
          setWorkoutExercises(exercises);
          setWorkoutSets(sets);
          setRenameWorkoutStatus(
            `This workout was changed elsewhere and is now called "${workout.name}". Press Rename again to use your name.`,
          );
          return workout;
        } catch {
          setRenameWorkoutStatus(
            "This workout was changed elsewhere. Reload the workout to see the latest version.",
          );
          return null;
        }
      }
      const message = error instanceof Error ? error.message : "Unknown error";
      setRenameWorkoutStatus(`Error: ${message}`);
      return null;
    } finally {
      setIsRenamingWorkout(false);
    }
  }

  async function handleDeleteWorkout(): Promise<string | null> {
    if (!selectedWorkout || isBusy) {
      return null;
    }
    const workoutId = selectedWorkout.id;
    setIsDeletingWorkout(true);
    setDeleteWorkoutStatus("Deleting...");

    try {
      await deleteWorkout(workoutId, selectedWorkout.revision);
      setSelectedWorkout(null);
      setWorkoutExercises([]);
      setWorkoutSets([]);
      setEditingSet(null);
      setDetailStatus(`Deleted ${selectedWorkout.name}`);
      return workoutId;
    } catch (error) {
      let message = error instanceof Error ? `Error: ${error.message}` : "Error: Unknown error";
      if (error instanceof ApiError && error.status === 409) {
        try {
          const [workout, exercises, sets] = await Promise.all([
            fetchWorkout(workoutId),
            fetchWorkoutExercises(workoutId),
            fetchWorkoutSets(workoutId),
          ]);
          setSelectedWorkout(workout);
          setWorkoutExercises(exercises);
          setWorkoutSets(sets);
          message =
            "This workout was changed elsewhere, so it was not deleted. Check the latest version before deleting.";
        } catch {
          message =
            "This workout was changed elsewhere. Reload the workout to see the latest version.";
        }
      }
      setDeleteWorkoutStatus(message);
      return null;
    } finally {
      setIsDeletingWorkout(false);
    }
  }

  async function handleCreateExercise(name: string): Promise<CustomExercise | null> {
    if (isBusy) {
      return null;
    }
    setIsCreatingExercise(true);
    setCreateExerciseStatus("Creating exercise...");

    let request = pendingCustomExercises.current.get(name);
    if (!request) {
      request = { id: generateUuid(), name };
      pendingCustomExercises.current.set(name, request);
    }

    try {
      const savedExercise = await createCustomExercise(request);
      pendingCustomExercises.current.delete(name);
      setExerciseLibrary((library) => ({
        ...library,
        custom: [
          ...library.custom.filter((exercise) => exercise.id !== savedExercise.id),
          savedExercise,
        ].sort((a, b) => a.name.localeCompare(b.name)),
      }));
      setCreateExerciseStatus("");
      return savedExercise;
    } catch (error) {
      if (error instanceof ApiError && error.status < 500) {
        pendingCustomExercises.current.delete(name);
      }
      const message = error instanceof Error ? error.message : "Unknown error";
      setCreateExerciseStatus(`Error: ${message}`);
      return null;
    } finally {
      setIsCreatingExercise(false);
    }
  }

  async function handleRenameExercise(exercise: CustomExercise, name: string) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    const exerciseId = exercise.id;
    setIsRenamingExercise(true);
    setRenameExerciseStatus({ exerciseId, message: "Renaming..." });

    try {
      const renamed = await updateCustomExercise(exerciseId, {
        name,
        expected_revision: exercise.revision,
      });
      setExerciseLibrary((library) => ({
        ...library,
        custom: library.custom
          .map((custom) => (custom.id === renamed.id ? renamed : custom))
          .sort((a, b) => a.name.localeCompare(b.name)),
      }));
      setWorkoutExercises((currentExercises) =>
        currentExercises.map((block) =>
          block.custom_exercise_id === renamed.id
            ? { ...block, exercise_name: renamed.name }
            : block,
        ),
      );
      setRenameExerciseStatus({ exerciseId, message: "Exercise renamed" });
    } catch (error) {
      let message = error instanceof Error ? `Error: ${error.message}` : "Error: Unknown error";
      if (error instanceof ApiError && error.status === 409) {
        try {
          const library = await fetchExerciseLibrary();
          setExerciseLibrary(library);
          setWorkoutExercises((currentExercises) =>
            currentExercises.map((block) => {
              const custom = library.custom.find((item) => item.id === block.custom_exercise_id);
              return custom ? { ...block, exercise_name: custom.name } : block;
            }),
          );
          const latest = library.custom.find((custom) => custom.id === exerciseId);
          if (latest && latest.revision !== exercise.revision) {
            message = `This exercise was renamed elsewhere to "${latest.name}". Press Rename again to use your name instead.`;
          }
        } catch {
          message = "Could not rename. Reload the workout and try again.";
        }
      }
      setRenameExerciseStatus({ exerciseId, message });
    } finally {
      setIsRenamingExercise(false);
    }
  }

  async function handleAddExercise(choice: ExerciseChoice) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    setIsAddingExercise(true);
    setAddExerciseStatus("Adding exercise...");

    const pendingKey = `${selectedWorkout.id}:${choice.id}`;
    let request = pendingExerciseRequests.current.get(pendingKey);

    if (!request) {
      request =
        choice.kind === "preset"
          ? { id: generateUuid(), preset_exercise_id: choice.id }
          : { id: generateUuid(), custom_exercise_id: choice.id };
      pendingExerciseRequests.current.set(pendingKey, request);
    }

    try {
      const savedExercise = await createWorkoutExercise(selectedWorkout.id, request);
      pendingExerciseRequests.current.delete(pendingKey);
      setWorkoutExercises((currentExercises) => [
        ...currentExercises.filter((exercise) => exercise.id !== savedExercise.id),
        savedExercise,
      ]);

      setSelectedWorkout((workout) => workout && { ...workout, revision: workout.revision + 1 });
      setAddExerciseStatus("");
    } catch (error) {
      if (error instanceof ApiError && error.status < 500) {
        pendingExerciseRequests.current.delete(pendingKey);
      }
      const message = error instanceof Error ? error.message : "Unknown error";
      setAddExerciseStatus(`Error: ${message}`);
    } finally {
      setIsAddingExercise(false);
    }
  }

  async function handleMoveExercise(exerciseId: string, direction: "up" | "down") {
    if (!selectedWorkout || isBusy) {
      return;
    }
    const from = workoutExercises.findIndex((exercise) => exercise.id === exerciseId);
    const to = direction === "up" ? from - 1 : from + 1;
    if (from === -1 || to < 0 || to >= workoutExercises.length) {
      return;
    }
    const reordered = [...workoutExercises];
    [reordered[from], reordered[to]] = [reordered[to], reordered[from]];

    setIsMovingExercise(true);
    setExerciseStatus(null);

    try {
      const result = await reorderWorkoutExercises(selectedWorkout.id, {
        exercise_ids: reordered.map((exercise) => exercise.id),
        expected_revision: selectedWorkout.revision,
      });
      const saved = new Map(result.exercises.map((exercise) => [exercise.id, exercise]));
      setWorkoutExercises(
        reordered.map((exercise) => ({ ...exercise, ...saved.get(exercise.id) })),
      );
      setSelectedWorkout({ ...selectedWorkout, revision: result.workout_revision });
    } catch (error) {
      let message = error instanceof Error ? `Error: ${error.message}` : "Error: Unknown error";
      if (error instanceof ApiError && error.status === 409) {
        try {
          const [workout, exercises, sets] = await Promise.all([
            fetchWorkout(selectedWorkout.id),
            fetchWorkoutExercises(selectedWorkout.id),
            fetchWorkoutSets(selectedWorkout.id),
          ]);
          setSelectedWorkout(workout);
          setWorkoutExercises(exercises);
          setWorkoutSets(sets);
          message = "This workout was changed elsewhere. Showing the latest version.";
        } catch {
          message =
            "This workout was changed elsewhere. Reload the workout to see the latest version.";
        }
      }
      setExerciseStatus({ exerciseId, message });
    } finally {
      setIsMovingExercise(false);
    }
  }

  async function handleDeleteExercise(exercise: WorkoutExercise) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    const exerciseId = exercise.id;
    setIsDeletingExercise(true);
    setExerciseStatus(null);

    try {
      await deleteWorkoutExercise(selectedWorkout.id, exerciseId, exercise.revision);
      pendingSetRequests.current.delete(exerciseId);
      setWorkoutExercises((currentExercises) =>
        currentExercises.filter((current) => current.id !== exerciseId),
      );
      setWorkoutSets((currentSets) =>
        currentSets.filter((set) => set.workout_exercise_id !== exerciseId),
      );
      setSelectedWorkout({ ...selectedWorkout, revision: selectedWorkout.revision + 1 });
    } catch (error) {
      let message = error instanceof Error ? `Error: ${error.message}` : "Error: Unknown error";
      if (error instanceof ApiError && error.status === 409) {
        try {
          const [workout, exercises, sets] = await Promise.all([
            fetchWorkout(selectedWorkout.id),
            fetchWorkoutExercises(selectedWorkout.id),
            fetchWorkoutSets(selectedWorkout.id),
          ]);
          setSelectedWorkout(workout);
          setWorkoutExercises(exercises);
          setWorkoutSets(sets);
          message =
            "This exercise was changed elsewhere, so it was not deleted. Check the latest version before deleting.";
        } catch {
          message =
            "This exercise was changed elsewhere. Reload the workout to see the latest version.";
        }
      }
      setExerciseStatus({ exerciseId, message });
    } finally {
      setIsDeletingExercise(false);
    }
  }

  async function handleAddSet(exerciseId: string) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    setIsAddingSet(true);
    setExerciseStatus({ exerciseId, message: "Adding set..." });

    let request = pendingSetRequests.current.get(exerciseId);
    if (!request) {
      const previousSet = workoutSets.findLast((set) => set.workout_exercise_id === exerciseId);
      request = {
        id: generateUuid(),
        workout_exercise_id: exerciseId,
        reps: previousSet?.reps ?? null,
        weight_kg: previousSet?.weight_kg ?? null,
      };
      pendingSetRequests.current.set(exerciseId, request);
    }

    try {
      const savedSet = await createWorkoutSet(selectedWorkout.id, request);
      pendingSetRequests.current.delete(exerciseId);
      setWorkoutSets((currentSets) => [
        ...currentSets.filter((set) => set.id !== savedSet.id),
        savedSet,
      ]);
      bumpExerciseRevision(exerciseId);
      setExerciseStatus(null);
    } catch (error) {
      if (error instanceof ApiError && error.status < 500) {
        pendingSetRequests.current.delete(exerciseId);
      }
      const message = error instanceof Error ? error.message : "Unknown error";
      setExerciseStatus({ exerciseId, message: `Error: ${message}` });
    } finally {
      setIsAddingSet(false);
    }
  }

  async function handleToggleSetCompleted(workoutSet: WorkoutSet) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    const exerciseId = workoutSet.workout_exercise_id;
    setIsTogglingSet(true);
    setExerciseStatus(null);

    try {
      const updatedSet = await updateWorkoutSet(selectedWorkout.id, workoutSet.id, {
        reps: workoutSet.reps,
        weight_kg: workoutSet.weight_kg,
        completed_at: workoutSet.completed_at === null ? new Date().toISOString() : null,
        expected_revision: workoutSet.revision,
      });
      setWorkoutSets((currentSets) =>
        currentSets.map((set) => (set.id === updatedSet.id ? updatedSet : set)),
      );
      bumpExerciseRevision(updatedSet.workout_exercise_id);
    } catch (error) {
      let message = error instanceof Error ? `Error: ${error.message}` : "Error: Unknown error";
      if (error instanceof ApiError && error.status === 409) {
        try {
          setWorkoutSets(await fetchWorkoutSets(selectedWorkout.id));
          message = "This set was changed elsewhere. Showing the latest version.";
        } catch {
          message = "This set was changed elsewhere. Reload the workout to see the latest version.";
        }
      }
      setExerciseStatus({ exerciseId, message });
    } finally {
      setIsTogglingSet(false);
    }
  }

  async function handleDeleteSet(workoutSet: WorkoutSet) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    const exerciseId = workoutSet.workout_exercise_id;
    setIsDeletingSet(true);
    setExerciseStatus(null);

    try {
      await deleteWorkoutSet(selectedWorkout.id, workoutSet.id, workoutSet.revision);
      setWorkoutSets((currentSets) => currentSets.filter((set) => set.id !== workoutSet.id));
      bumpExerciseRevision(exerciseId);
    } catch (error) {
      let message = error instanceof Error ? `Error: ${error.message}` : "Error: Unknown error";
      if (error instanceof ApiError && error.status === 409) {
        try {
          setWorkoutSets(await fetchWorkoutSets(selectedWorkout.id));
          message =
            "This set was changed elsewhere, so it was not deleted. Check the latest version before deleting.";
        } catch {
          message = "This set was changed elsewhere. Reload the workout to see the latest version.";
        }
      }
      setExerciseStatus({ exerciseId, message });
    } finally {
      setIsDeletingSet(false);
    }
  }

  async function handleUpdateWorkoutSet() {
    if (
      !selectedWorkout ||
      !editingSet ||
      isUpdatingSet ||
      isLoadingDetail ||
      hasSetConflict ||
      isReloadingSet
    ) {
      return;
    }
    setIsUpdatingSet(true);
    setUpdateSetStatus("Editing...");

    try {
      const updatedSet = await updateWorkoutSet(selectedWorkout.id, editingSet.id, {
        reps: parseOptionalNumber(editReps),
        weight_kg: parseOptionalNumber(editWeightKg),
        completed_at: editingSet.completed_at,
        expected_revision: editingSet.revision,
      });
      setWorkoutSets((currentSets) =>
        currentSets.map((set) => (set.id === updatedSet.id ? updatedSet : set)),
      );
      bumpExerciseRevision(updatedSet.workout_exercise_id);
      setUpdateSetStatus("Set updated");
      setEditingSet(null);
      setHasSetConflict(false);
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) {
        setUpdateSetStatus("This set has changed. Your edits have been kept.");
        setHasSetConflict(true);
      } else {
        const message = error instanceof Error ? error.message : "Unknown error";
        setUpdateSetStatus(`Error: ${message}`);
      }
    } finally {
      setIsUpdatingSet(false);
    }
  }

  async function handleReloadWorkoutSet() {
    if (!selectedWorkout || !editingSet || !hasSetConflict || isBusy) {
      return;
    }
    setIsReloadingSet(true);
    setUpdateSetStatus("Reloading latest set...");
    try {
      const sets = await fetchWorkoutSets(selectedWorkout.id);
      setWorkoutSets(sets);
      const latestSet = sets.find((set) => set.id === editingSet.id);

      if (!latestSet) {
        throw new Error("This set no longer exists.");
      }
      setEditingSet(latestSet);
      setHasSetConflict(false);
      setUpdateSetStatus("Latest set loaded. Review your edits before saving");
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setUpdateSetStatus(`Error: ${message}`);
    } finally {
      setIsReloadingSet(false);
    }
  }

  function handleEditButton(workoutSet: WorkoutSet) {
    if (
      isUpdatingSet ||
      isReloadingSet ||
      isDeletingSet ||
      isDeletingExercise ||
      isDeletingWorkout
    ) {
      return;
    }
    setEditingSet(workoutSet);
    setEditReps(String(workoutSet.reps ?? ""));
    setEditWeightKg(String(workoutSet.weight_kg ?? ""));
    setUpdateSetStatus("");
    setHasSetConflict(false);
  }

  function handleCancelEdit() {
    if (isUpdatingSet || isReloadingSet) {
      return;
    }
    setEditingSet(null);
    setHasSetConflict(false);
    setUpdateSetStatus("");
  }

  return {
    selectedWorkout,
    detailStatus,
    renameWorkoutStatus,
    deleteWorkoutStatus,
    isDeletingWorkout,
    workoutExercises,
    workoutSets,
    editingSet,
    editReps,
    editWeightKg,
    isUpdatingSet,
    updateSetStatus,
    hasSetConflict,
    isReloadingSet,
    isDeletingSet,
    isDeletingExercise,
    exerciseStatus,
    exerciseLibrary,
    addExerciseStatus,
    createExerciseStatus,
    renameExerciseStatus,
    isBusy,
    setEditReps,
    setEditWeightKg,
    loadWorkout,
    handleRenameWorkout,
    handleDeleteWorkout,
    handleCreateExercise,
    handleRenameExercise,
    handleAddExercise,
    handleMoveExercise,
    handleDeleteExercise,
    handleAddSet,
    handleToggleSetCompleted,
    handleDeleteSet,
    handleUpdateWorkoutSet,
    handleReloadWorkoutSet,
    handleEditButton,
    handleCancelEdit,
  };
}
