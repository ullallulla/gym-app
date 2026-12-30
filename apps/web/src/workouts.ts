import { toApiError } from "./api";

export type Workout = {
  id: string;
  user_id: string;
  name: string;
  started_at: string;
  created_at: string;
  revision: number;
};

export type CreateWorkoutRequest = {
  id?: string;
  name: string;
  started_at: string;
};

export function generateUuid(): string {
  if (typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export async function checkApiHealth(): Promise<string> {
  const url = "/api/health";
  const response = await fetch(url);
  if (!response.ok) {
    throw await toApiError(response);
  }
  const result: { status: string } = await response.json();
  return result.status;
}

export async function fetchWorkout(id: string): Promise<Workout> {
  const url = `/api/workouts/${id}`;
  const response = await fetch(url);
  if (!response.ok) {
    throw await toApiError(response);
  }
  const result: Workout = await response.json();
  return result;
}

export async function fetchWorkouts(): Promise<Workout[]> {
  const url = "/api/workouts";
  const response = await fetch(url);
  if (!response.ok) {
    throw await toApiError(response);
  }
  const result: Workout[] = await response.json();
  return result;
}

export async function createWorkout(request: CreateWorkoutRequest): Promise<Workout> {
  const response = await fetch("/api/workouts", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }
  const workout: Workout = await response.json();
  return workout;
}

export type UpdateWorkoutRequest = {
  name: string;
  expected_revision: number;
};

export async function updateWorkout(id: string, request: UpdateWorkoutRequest): Promise<Workout> {
  const response = await fetch(`/api/workouts/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw await toApiError(response);
  }
  const workout: Workout = await response.json();
  return workout;
}

export async function deleteWorkout(id: string, expectedRevision: number): Promise<void> {
  const url = `/api/workouts/${id}?expected_revision=${expectedRevision}`;
  const response = await fetch(url, { method: "DELETE" });
  if (!response.ok && response.status !== 404) {
    throw await toApiError(response);
  }
}
