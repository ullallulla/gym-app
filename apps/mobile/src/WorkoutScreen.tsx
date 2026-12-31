import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  BackHandler,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";
import { useSQLiteContext } from "expo-sqlite";
import type { Workout } from "./database";
import { SetRow } from "./SetRow";
import {
  addWorkoutExercise,
  addWorkoutSet,
  createCustomExercise,
  deleteWorkout,
  deleteWorkoutExercise,
  deleteWorkoutSet,
  listExerciseChoices,
  listWorkoutExercises,
  renameWorkout,
  reorderWorkoutExercises,
  updateWorkoutSet,
  type ExerciseChoice,
  type WorkoutExercise,
} from "./workoutDetail";

type WorkoutScreenProps = {
  workout: Workout;
  onBack: () => void;
};

export function WorkoutScreen({ workout, onBack }: WorkoutScreenProps) {
  const db = useSQLiteContext();
  const [exercises, setExercises] = useState<WorkoutExercise[]>([]);
  const [choices, setChoices] = useState<ExerciseChoice[]>([]);
  const [isChoosing, setIsChoosing] = useState(false);
  const [newName, setNewName] = useState("");
  const [name, setName] = useState(workout.name);
  const [draftName, setDraftName] = useState<string | null>(null);
  const [status, setStatus] = useState("");

  const refresh = useCallback(async () => {
    setExercises(await listWorkoutExercises(db, workout.id));
    setChoices(await listExerciseChoices(db));
  }, [db, workout.id]);

  useEffect(() => {
    refresh().catch((error: unknown) => setStatus(`Error: ${String(error)}`));
  }, [refresh]);

  useEffect(() => {
    const subscription = BackHandler.addEventListener("hardwareBackPress", () => {
      onBack();
      return true;
    });
    return () => subscription.remove();
  }, [onBack]);

  async function save(write: () => Promise<void>) {
    try {
      await write();
      setStatus("");
      await refresh();
    } catch (error) {
      setStatus(error instanceof Error ? error.message : String(error));
    }
  }

  async function removeWorkout() {
    try {
      await deleteWorkout(db, workout.id);
      onBack();
    } catch (error) {
      setStatus(error instanceof Error ? error.message : String(error));
    }
  }

  function saveName(draft: string) {
    void save(async () => {
      await renameWorkout(db, workout.id, draft);
      setName(draft.trim());
      setDraftName(null);
    });
  }

  function moveExercise(from: number, to: number) {
    const ids = exercises.map((exercise) => exercise.id);
    [ids[from], ids[to]] = [ids[to], ids[from]];
    void save(() => reorderWorkoutExercises(db, workout.id, ids));
  }

  function chooseExercise(choice: ExerciseChoice) {
    setIsChoosing(false);
    void save(() => addWorkoutExercise(db, workout.id, choice));
  }

  function createAndChoose() {
    void save(async () => {
      const choice = await createCustomExercise(db, newName);
      setNewName("");
      setIsChoosing(false);
      await addWorkoutExercise(db, workout.id, choice);
    });
  }

  return (
    <KeyboardAvoidingView
      style={styles.screen}
      behavior={Platform.OS === "ios" ? "padding" : "height"}
    >
      <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
        <Pressable accessibilityRole="button" style={styles.back} onPress={onBack}>
          <Text style={styles.link}>‹ Workouts</Text>
        </Pressable>
        {draftName === null ? (
          <View>
            <Text style={styles.title}>{name}</Text>
            <Pressable
              accessibilityRole="button"
              style={styles.back}
              onPress={() => setDraftName(name)}
            >
              <Text style={styles.link}>Rename</Text>
            </Pressable>
          </View>
        ) : (
          <View>
            <TextInput
              accessibilityLabel="Workout name"
              style={styles.input}
              autoFocus
              value={draftName}
              onChangeText={setDraftName}
            />
            <Pressable
              accessibilityRole="button"
              style={[styles.secondaryButton, draftName.trim() === "" && styles.disabled]}
              disabled={draftName.trim() === ""}
              onPress={() => saveName(draftName)}
            >
              <Text style={styles.link}>Save name</Text>
            </Pressable>
            <Pressable
              accessibilityRole="button"
              style={styles.secondaryButton}
              onPress={() => setDraftName(null)}
            >
              <Text style={styles.link}>Cancel</Text>
            </Pressable>
          </View>
        )}
        {status !== "" && <Text style={styles.error}>{status}</Text>}
        {exercises.length === 0 && <Text style={styles.detail}>No exercises yet.</Text>}
        {exercises.map((exercise, index) => (
          <View key={exercise.id} style={styles.exercise}>
            <Text style={styles.exerciseName}>{exercise.exercise_name}</Text>
            <View style={styles.moveRow}>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Move ${exercise.exercise_name} up`}
                style={[styles.back, index === 0 && styles.disabled]}
                disabled={index === 0}
                onPress={() => moveExercise(index, index - 1)}
              >
                <Text style={styles.link}>Move up</Text>
              </Pressable>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Move ${exercise.exercise_name} down`}
                style={[styles.back, index === exercises.length - 1 && styles.disabled]}
                disabled={index === exercises.length - 1}
                onPress={() => moveExercise(index, index + 1)}
              >
                <Text style={styles.link}>Move down</Text>
              </Pressable>
            </View>
            {exercise.sets.map((set, setIndex) => (
              <SetRow
                key={set.id}
                number={setIndex + 1}
                set={set}
                onSave={(values) => void save(() => updateWorkoutSet(db, set, values))}
                onDelete={() => void save(() => deleteWorkoutSet(db, set))}
              />
            ))}
            <Pressable
              accessibilityRole="button"
              style={styles.secondaryButton}
              onPress={() => void save(() => addWorkoutSet(db, exercise.id))}
            >
              <Text style={styles.link}>Add set</Text>
            </Pressable>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={`Delete ${exercise.exercise_name}`}
              style={styles.secondaryButton}
              onPress={() =>
                Alert.alert(`Delete ${exercise.exercise_name}?`, "Its sets are deleted too.", [
                  { text: "Cancel", style: "cancel" },
                  {
                    text: "Delete",
                    style: "destructive",
                    onPress: () =>
                      void save(() => deleteWorkoutExercise(db, workout.id, exercise.id)),
                  },
                ])
              }
            >
              <Text style={styles.deleteText}>Delete exercise</Text>
            </Pressable>
          </View>
        ))}
        <Pressable
          accessibilityRole="button"
          style={styles.button}
          onPress={() => setIsChoosing((current) => !current)}
        >
          <Text style={styles.buttonText}>{isChoosing ? "Cancel" : "Add exercise"}</Text>
        </Pressable>
        {isChoosing && (
          <View style={styles.exercise}>
            {choices.map((choice) => (
              <Pressable
                key={choice.id}
                accessibilityRole="button"
                style={styles.choice}
                onPress={() => chooseExercise(choice)}
              >
                <Text style={styles.choiceText}>{choice.name}</Text>
              </Pressable>
            ))}
            <TextInput
              style={styles.input}
              placeholder="Or create your own"
              placeholderTextColor="#6b6375"
              value={newName}
              onChangeText={setNewName}
            />
            <Pressable
              accessibilityRole="button"
              style={[styles.secondaryButton, newName.trim() === "" && styles.disabled]}
              disabled={newName.trim() === ""}
              onPress={createAndChoose}
            >
              <Text style={styles.link}>Create and add</Text>
            </Pressable>
          </View>
        )}
        <Pressable
          accessibilityRole="button"
          style={styles.secondaryButton}
          onPress={() =>
            Alert.alert(`Delete ${name}?`, "All of its exercises and sets are deleted too.", [
              { text: "Cancel", style: "cancel" },
              { text: "Delete", style: "destructive", onPress: () => void removeWorkout() },
            ])
          }
        >
          <Text style={styles.deleteText}>Delete workout</Text>
        </Pressable>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: "#fff" },
  content: { paddingHorizontal: 16, paddingTop: 56, paddingBottom: 48, gap: 16 },
  back: { minHeight: 44, justifyContent: "center", alignSelf: "flex-start" },
  link: { fontSize: 17, fontWeight: "600", color: "#7a1fc2" },
  title: { fontSize: 32, fontWeight: "600", color: "#08060d" },
  detail: { fontSize: 16, color: "#6b6375" },
  error: { fontSize: 16, color: "#b00020" },
  exercise: { gap: 8, borderWidth: 1, borderColor: "#e5e4e7", borderRadius: 14, padding: 12 },
  moveRow: { flexDirection: "row", gap: 24 },
  exerciseName: { fontSize: 20, fontWeight: "600", color: "#08060d" },
  button: { backgroundColor: "#7a1fc2", borderRadius: 10, padding: 16, alignItems: "center" },
  buttonText: { color: "#fff", fontSize: 18, fontWeight: "600" },
  secondaryButton: { minHeight: 48, alignItems: "center", justifyContent: "center" },
  deleteText: { fontSize: 17, fontWeight: "600", color: "#b00020" },
  disabled: { opacity: 0.4 },
  choice: { minHeight: 48, justifyContent: "center", borderBottomWidth: 1, borderColor: "#e5e4e7" },
  choiceText: { fontSize: 18, color: "#08060d" },
  input: {
    borderWidth: 1,
    borderColor: "#c9c6d0",
    borderRadius: 10,
    padding: 14,
    fontSize: 18,
    color: "#08060d",
  },
});
