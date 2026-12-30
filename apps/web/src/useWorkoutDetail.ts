import { useState } from "react";
import { fetchWorkout, type Workout } from "./workouts";
import { fetchWorkoutExercises, type WorkoutExercise } from "./workoutExercises";
import { fetchWorkoutSets, updateWorkoutSet, type WorkoutSet } from "./workoutSets";
import { ApiError } from "./api";

export type WorkoutDetailState = ReturnType<typeof useWorkoutDetail>;

function parseOptionalNumber(value: string): number | null {
  return value.trim() === "" ? null : Number(value);
}

export function useWorkoutDetail() {
  const [selectedWorkout, setSelectedWorkout] = useState<Workout | null>(null);
  const [detailStatus, setDetailStatus] = useState("");
  const [isLoadingDetail, setIsLoadingDetail] = useState(false);
  const [workoutExercises, setWorkoutExercises] = useState<WorkoutExercise[]>([]);
  const [workoutSets, setWorkoutSets] = useState<WorkoutSet[]>([]);
  const [editingSet, setEditingSet] = useState<WorkoutSet | null>(null);
  const [editReps, setEditReps] = useState("");
  const [editWeightKg, setEditWeightKg] = useState("");
  const [isUpdatingSet, setIsUpdatingSet] = useState(false);
  const [updateSetStatus, setUpdateSetStatus] = useState("");
  const [hasSetConflict, setHasSetConflict] = useState(false);
  const [isReloadingSet, setIsReloadingSet] = useState(false);

  const isBusy = isLoadingDetail || isUpdatingSet || isReloadingSet;

  async function loadWorkout(id: string) {
    if (isLoadingDetail || isUpdatingSet || isReloadingSet) {
      return;
    }

    setDetailStatus("Loading...");
    setIsLoadingDetail(true);
    setSelectedWorkout(null);
    setWorkoutExercises([]);
    setWorkoutSets([]);
    setEditingSet(null);
    setUpdateSetStatus("");
    setHasSetConflict(false);

    try {
      const [workout, exercises, sets] = await Promise.all([
        fetchWorkout(id),
        fetchWorkoutExercises(id),
        fetchWorkoutSets(id),
      ]);
      setSelectedWorkout(workout);
      setWorkoutExercises(exercises);
      setDetailStatus("Loaded");
      setWorkoutSets(sets);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown error";
      setDetailStatus(`Error: ${message}`);
    } finally {
      setIsLoadingDetail(false);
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
    if (
      !selectedWorkout ||
      !editingSet ||
      !hasSetConflict ||
      isReloadingSet ||
      isUpdatingSet ||
      isLoadingDetail
    ) {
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
    isBusy,
    setEditReps,
    setEditWeightKg,
    loadWorkout,
    handleUpdateWorkoutSet,
    handleReloadWorkoutSet,
    handleEditButton,
    handleCancelEdit,
  };
}
