import { useCallback, useEffect, useState } from "react";
import { FlatList, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSQLiteContext } from "expo-sqlite";
import { addWorkout, listWorkouts, type Workout } from "./database";
import { shareBackup } from "./shareBackup";

type WorkoutsScreenProps = {
  onSelect: (workout: Workout) => void;
};

export function WorkoutsScreen({ onSelect }: WorkoutsScreenProps) {
  const db = useSQLiteContext();
  const [workouts, setWorkouts] = useState<Workout[]>([]);
  const [name, setName] = useState("");
  const [status, setStatus] = useState("");
  const [isSaving, setIsSaving] = useState(false);
  const [isSharing, setIsSharing] = useState(false);
  const trimmedName = name.trim();
  const isDisabled = isSaving || trimmedName === "";

  const refresh = useCallback(async () => {
    setWorkouts(await listWorkouts(db));
  }, [db]);

  useEffect(() => {
    refresh().catch((error: unknown) => setStatus(`Error: ${String(error)}`));
  }, [refresh]);

  async function handleSave() {
    if (isDisabled) {
      return;
    }
    setIsSaving(true);
    setStatus("");
    try {
      await addWorkout(db, trimmedName);
      setName("");
      await refresh();
    } catch (error) {
      setStatus(`Error: ${String(error)}`);
    } finally {
      setIsSaving(false);
    }
  }

  async function handleShare() {
    setIsSharing(true);
    setStatus("");
    try {
      await shareBackup(db);
    } catch (error) {
      setStatus(`Error: ${String(error)}`);
    } finally {
      setIsSharing(false);
    }
  }

  return (
    <View style={styles.screen}>
      <Text style={styles.title}>Workouts</Text>
      <TextInput
        style={styles.input}
        placeholder="Workout name"
        placeholderTextColor="#6b6375"
        value={name}
        onChangeText={setName}
        editable={!isSaving}
      />
      <Pressable
        accessibilityRole="button"
        style={[styles.button, isDisabled && styles.buttonDisabled]}
        disabled={isDisabled}
        onPress={() => void handleSave()}
      >
        <Text style={styles.buttonText}>Save workout</Text>
      </Pressable>
      {status !== "" && <Text style={styles.error}>{status}</Text>}
      <FlatList
        style={styles.list}
        data={workouts}
        keyExtractor={(workout) => workout.id}
        keyboardShouldPersistTaps="handled"
        ListEmptyComponent={<Text style={styles.detail}>No workouts yet.</Text>}
        renderItem={({ item }) => (
          <Pressable accessibilityRole="button" style={styles.row} onPress={() => onSelect(item)}>
            <Text style={styles.name}>{item.name}</Text>
            <Text style={styles.detail}>{new Date(item.started_at).toLocaleString()}</Text>
          </Pressable>
        )}
      />
      <View style={styles.backup}>
        <Pressable
          accessibilityRole="button"
          style={[styles.secondaryButton, isSharing && styles.buttonDisabled]}
          disabled={isSharing}
          onPress={() => void handleShare()}
        >
          <Text style={styles.secondaryButtonText}>Share backup</Text>
        </Pressable>
        <Text style={styles.detail}>
          The file is not encrypted. Anyone who has it can read your workouts.
        </Text>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: "#fff", paddingHorizontal: 20, paddingTop: 64, gap: 12 },
  title: { fontSize: 32, fontWeight: "600", color: "#08060d" },
  input: {
    borderWidth: 1,
    borderColor: "#c9c6d0",
    borderRadius: 10,
    padding: 14,
    fontSize: 18,
    color: "#08060d",
  },
  button: { backgroundColor: "#7a1fc2", borderRadius: 10, padding: 16, alignItems: "center" },
  buttonDisabled: { opacity: 0.4 },
  buttonText: { color: "#fff", fontSize: 18, fontWeight: "600" },
  list: { flex: 1 },
  backup: { gap: 8, paddingBottom: 32 },
  secondaryButton: {
    borderWidth: 1,
    borderColor: "#7a1fc2",
    borderRadius: 10,
    padding: 14,
    alignItems: "center",
  },
  secondaryButtonText: { color: "#7a1fc2", fontSize: 18, fontWeight: "600" },
  error: { color: "#b00020", fontSize: 16 },
  row: { paddingVertical: 14, borderBottomWidth: 1, borderBottomColor: "#e5e4e7" },
  name: { fontSize: 18, color: "#08060d" },
  detail: { fontSize: 14, color: "#6b6375" },
});
