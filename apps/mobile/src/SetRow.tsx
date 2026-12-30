import { useState } from "react";
import { Alert, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { parseReps, parseWeight } from "./numbers";
import type { SetValues, WorkoutSet } from "./workoutDetail";

type SetRowProps = {
  number: number;
  set: WorkoutSet;
  onSave: (values: SetValues) => void;
  onDelete: () => void;
};

export function SetRow({ number, set, onSave, onDelete }: SetRowProps) {
  const [repsText, setRepsText] = useState(String(set.reps ?? ""));
  const [weightText, setWeightText] = useState(String(set.weight_kg ?? ""));
  const reps = parseReps(repsText);
  const weight = parseWeight(weightText);
  const isDone = set.completed_at !== null;
  const canBeDone = typeof reps === "number" && typeof weight === "number";

  function saveValues(nextReps: number | null | undefined, nextWeight: number | null | undefined) {
    if (nextReps === undefined || nextWeight === undefined) {
      return;
    }
    if (isDone && (nextReps === null || nextWeight === null)) {
      return;
    }
    onSave({ reps: nextReps, weight_kg: nextWeight, completed_at: set.completed_at });
  }

  function toggleDone() {
    if (reps === undefined || weight === undefined) {
      return;
    }
    onSave({ reps, weight_kg: weight, completed_at: isDone ? null : new Date().toISOString() });
  }

  function restoreSavedValues() {
    if (reps === undefined || (isDone && reps === null)) {
      setRepsText(String(set.reps ?? ""));
    }
    if (weight === undefined || (isDone && weight === null)) {
      setWeightText(String(set.weight_kg ?? ""));
    }
  }

  return (
    <View style={[styles.row, isDone && styles.rowDone]}>
      <Text style={styles.number}>{number}</Text>
      <TextInput
        accessibilityLabel={`Set ${number} weight in kilograms`}
        style={[styles.input, weight === undefined && styles.inputInvalid]}
        keyboardType="decimal-pad"
        selectTextOnFocus
        value={weightText}
        onChangeText={(text) => {
          setWeightText(text);
          saveValues(reps, parseWeight(text));
        }}
        onBlur={restoreSavedValues}
      />
      <Text style={styles.unit}>kg ×</Text>
      <TextInput
        accessibilityLabel={`Set ${number} reps`}
        style={[styles.input, reps === undefined && styles.inputInvalid]}
        keyboardType="number-pad"
        selectTextOnFocus
        value={repsText}
        onChangeText={(text) => {
          setRepsText(text);
          saveValues(parseReps(text), weight);
        }}
        onBlur={restoreSavedValues}
      />
      <Pressable
        accessibilityRole="checkbox"
        accessibilityLabel={`Set ${number} done`}
        accessibilityState={{ checked: isDone, disabled: !canBeDone }}
        style={[styles.done, isDone && styles.doneChecked, !canBeDone && styles.disabled]}
        disabled={!canBeDone}
        onPress={toggleDone}
      >
        <Text style={[styles.doneText, isDone && styles.doneTextChecked]}>✓</Text>
      </Pressable>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`Delete set ${number}`}
        style={styles.delete}
        onPress={() =>
          Alert.alert(`Delete set ${number}?`, undefined, [
            { text: "Cancel", style: "cancel" },
            { text: "Delete", style: "destructive", onPress: onDelete },
          ])
        }
      >
        <Text style={styles.deleteText}>✕</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 8, padding: 6, borderRadius: 10 },
  rowDone: { backgroundColor: "#e6f6ea" },
  number: { width: 20, fontSize: 16, color: "#6b6375", textAlign: "center" },
  input: {
    flex: 1,
    minHeight: 48,
    borderWidth: 1,
    borderColor: "#c9c6d0",
    borderRadius: 10,
    paddingHorizontal: 8,
    fontSize: 18,
    textAlign: "center",
    color: "#08060d",
    backgroundColor: "#fff",
  },
  inputInvalid: { borderColor: "#b00020" },
  unit: { fontSize: 16, color: "#6b6375" },
  done: {
    width: 48,
    height: 48,
    borderRadius: 10,
    borderWidth: 1,
    borderColor: "#c9c6d0",
    alignItems: "center",
    justifyContent: "center",
    backgroundColor: "#fff",
  },
  doneChecked: { backgroundColor: "#1f7a3a", borderColor: "#1f7a3a" },
  doneText: { fontSize: 20, color: "#6b6375" },
  doneTextChecked: { color: "#fff" },
  disabled: { opacity: 0.4 },
  delete: { width: 40, height: 48, alignItems: "center", justifyContent: "center" },
  deleteText: { fontSize: 18, color: "#6b6375" },
});
