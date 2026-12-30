import { useRef, useState } from "react";
import { fetchWorkout, generateUuid, type Workout } from "./workouts";
import { fetchExerciseLibrary, type ExerciseChoice, type ExerciseLibrary } from "./exercises";
import {
  createWorkoutExercise,
  fetchWorkoutExercises,
  type CreateWorkoutExerciseRequest,
  type WorkoutExercise,
} from "./workoutExercises";
import {
  createWorkoutSet,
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
  const [exerciseStatus, setExerciseStatus] = useState<ExerciseStatus | null>(null);
  const pendingSetRequests = useRef(new Map<string, CreateWorkoutSetRequest>());

  const [isAddingExercise, setIsAddingExercise] = useState(false);
  const [addExerciseStatus, setAddExerciseStatus] = useState("");
  const pendingExerciseRequests = useRef(new Map<string, CreateWorkoutExerciseRequest>());

  const isBusy =
    isLoadingDetail ||
    isUpdatingSet ||
    isReloadingSet ||
    isAddingSet ||
    isTogglingSet ||
    isAddingExercise;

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
    setAddExerciseStatus("");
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

  async function handleAddSet(exerciseId: string) {
    if (!selectedWorkout || isBusy) {
      return;
    }
    setIsAddingSet(true);
    setExerciseStatus({ exerciseId, message: "Adding set..." });

    // Resend an unconfirmed request unchanged, so the server can recognize the retry.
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
    if (isUpdatingSet || isReloadingSet) {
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
    workoutExercises,
    workoutSets,
    editingSet,
    editReps,
    editWeightKg,
    isUpdatingSet,
    updateSetStatus,
    hasSetConflict,
    isReloadingSet,
    exerciseStatus,
    exerciseLibrary,
    addExerciseStatus,
    isBusy,
    setEditReps,
    setEditWeightKg,
    loadWorkout,
    handleAddExercise,
    handleAddSet,
    handleToggleSetCompleted,
    handleUpdateWorkoutSet,
    handleReloadWorkoutSet,
    handleEditButton,
    handleCancelEdit,
  };
}
