import { useState } from "react";
import { fetchWorkout, type Workout } from "./workouts";
import {
  createWorkoutSet,
  fetchWorkoutSets,
  updateWorkoutSet,
  type WorkoutSet,
} from "./workoutSets";
import { ApiError } from "./api";

export type WorkoutDetailState = ReturnType<typeof useWorkoutDetail>;

export function useWorkoutDetail() {
  const [selectedWorkout, setSelectedWorkout] = useState<Workout | null>(null);
  const [detailStatus, setDetailStatus] = useState("");
  const [isLoadingDetail, setIsLoadingDetail] = useState(false);
  const [workoutSets, setWorkoutSets] = useState<WorkoutSet[]>([]);
  const [exerciseName, setExerciseName] = useState("");
  const [reps, setReps] = useState("");
  const [weightKg, setWeightKg] = useState("");
  const [isCreatingSet, setIsCreatingSet] = useState(false);
  const [createSetStatus, setCreateSetStatus] = useState("");
  const [editingSet, setEditingSet] = useState<WorkoutSet | null>(null);
  const [editExerciseName, setEditExerciseName] = useState("");
  const [editReps, setEditReps] = useState("");
  const [editWeightKg, setEditWeightKg] = useState("");
  const [isUpdatingSet, setIsUpdatingSet] = useState(false);
  const [updateSetStatus, setUpdateSetStatus] = useState("");
  const [hasSetConflict, setHasSetConflict] = useState(false);
  const [isReloadingSet, setIsReloadingSet] = useState(false);

  const isBusy = isLoadingDetail || isCreatingSet || isUpdatingSet || isReloadingSet;

  async function loadWorkout(id: string) {
    if (isLoadingDetail || isCreatingSet || isUpdatingSet || isReloadingSet) {
      return;
    }

    setDetailStatus("Loading...");
    setIsLoadingDetail(true);
    setSelectedWorkout(null);
    setWorkoutSets([]);
    setExerciseName("");
    setReps("");
    setWeightKg("");
    setCreateSetStatus("");
    setEditingSet(null);
    setUpdateSetStatus("");
    setHasSetConflict(false);

    try {
      const workout = await fetchWorkout(id);
      const sets = await fetchWorkoutSets(id);
      setSelectedWorkout(workout);
      setDetailStatus("Loaded");
      setWorkoutSets(sets);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setDetailStatus(`Error: ${message}`);
    } finally {
      setIsLoadingDetail(false);
    }
  }

  async function handleCreateWorkoutSet() {
    if (!selectedWorkout || isCreatingSet || isReloadingSet) {
      return;
    }
    setIsCreatingSet(true);
    setCreateSetStatus("Saving...");
    try {
      const createdSet = await createWorkoutSet(selectedWorkout.id, {
        exercise_name: exerciseName.trim(),
        reps: Number(reps),
        weight_kg: Number(weightKg),
      });
      setWorkoutSets((currentSets) => [...currentSets, createdSet]);
      setExerciseName("");
      setReps("");
      setWeightKg("");
      setCreateSetStatus("Set added");
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setCreateSetStatus(`Error: ${message}`);
    } finally {
      setIsCreatingSet(false);
    }
  }

  async function handleUpdateWorkoutSet() {
    if (!editingSet || isUpdatingSet || isLoadingDetail || hasSetConflict || isReloadingSet) {
      return;
    }
    setIsUpdatingSet(true);
    setUpdateSetStatus("Editing...");

    try {
      const updatedSet = await updateWorkoutSet(editingSet.workout_id, editingSet.id, {
        exercise_name: editExerciseName.trim(),
        reps: Number(editReps),
        weight_kg: Number(editWeightKg),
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
    if (
      !editingSet ||
      !hasSetConflict ||
      isReloadingSet ||
      isUpdatingSet ||
      isCreatingSet ||
      isLoadingDetail
    ) {
      return;
    }
    setIsReloadingSet(true);
    setUpdateSetStatus("Reloading latest set...");
    try {
      const sets = await fetchWorkoutSets(editingSet.workout_id);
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
    setEditExerciseName(workoutSet.exercise_name);
    setEditReps(String(workoutSet.reps));
    setEditWeightKg(String(workoutSet.weight_kg));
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
    workoutSets,
    exerciseName,
    reps,
    weightKg,
    isCreatingSet,
    createSetStatus,
    editingSet,
    editExerciseName,
    editReps,
    editWeightKg,
    isUpdatingSet,
    updateSetStatus,
    hasSetConflict,
    isReloadingSet,
    isBusy,
    setExerciseName,
    setReps,
    setWeightKg,
    setEditExerciseName,
    setEditReps,
    setEditWeightKg,
    loadWorkout,
    handleCreateWorkoutSet,
    handleUpdateWorkoutSet,
    handleReloadWorkoutSet,
    handleEditButton,
    handleCancelEdit,
  };
}
