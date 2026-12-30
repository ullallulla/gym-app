import { StatusBar } from "expo-status-bar";
import { SQLiteProvider } from "expo-sqlite";
import { setUpDatabase } from "./src/database";
import { WorkoutsScreen } from "./src/WorkoutsScreen";

export default function App() {
  return (
    <SQLiteProvider databaseName="gym.db" onInit={setUpDatabase}>
      <WorkoutsScreen />
      <StatusBar style="dark" />
    </SQLiteProvider>
  );
}
