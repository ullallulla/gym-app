import { File, Paths } from "expo-file-system";
import { createBackup } from "./backup";
import type { SQLiteDatabase } from "expo-sqlite";
import * as Sharing from "expo-sharing";

export async function shareBackup(db: SQLiteDatabase): Promise<void> {
  const backup = await createBackup(db);
  const file = new File(Paths.cache, `gym-app-backup-${backup.exported_at.slice(0, 10)}.json`);
  await file.write(JSON.stringify(backup, null, 2));
  await Sharing.shareAsync(file.uri, { mimeType: "application/json" });
}
