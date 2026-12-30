import { useCallback, useState } from "react";
import { StatusBar } from "expo-status-bar";
import { SQLiteProvider } from "expo-sqlite";
import { setUpDatabase, type Workout } from "./src/database";
import { WorkoutScreen } from "./src/WorkoutScreen";
import { WorkoutsScreen } from "./src/WorkoutsScreen";

export default function App() {
  const [selectedWorkout, setSelectedWorkout] = useState<Workout | null>(null);
  const goBack = useCallback(() => setSelectedWorkout(null), []);

  return (
    <SQLiteProvider databaseName="gym.db" onInit={setUpDatabase}>
      {selectedWorkout ? (
        <WorkoutScreen workout={selectedWorkout} onBack={goBack} />
      ) : (
        <WorkoutsScreen onSelect={setSelectedWorkout} />
      )}
      <StatusBar style="dark" />
    </SQLiteProvider>
  );
}
