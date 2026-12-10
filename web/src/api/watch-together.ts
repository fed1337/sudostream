import { getAccessToken } from "@/lib/auth-storage";

export type WatchPlayMethod = "directPlay" | "hls";

export type WatchPlayhead = {
  playing: boolean;
  positionSeconds: number;
  updatedAt: string;
  seq: number;
};

export type WatchRoom = {
  id: string;
  mediaPath: string;
  playMethod: WatchPlayMethod;
  masterUrl?: string;
  streamUrl?: string;
  status: string;
  expiresAt: string;
  hostUserId: string;
  memberId?: string;
  memberCount: number;
  playhead: WatchPlayhead;
};

export class WatchRoomError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "WatchRoomError";
    this.status = status;
  }
}

export function watchMemberStorageKey(roomID: string): string {
  return `sudostream.watchTogether.${roomID}`;
}

export async function createWatchRoom(
  mediaPath: string,
  playMethod: WatchPlayMethod,
): Promise<WatchRoom> {
  return sendJSON<WatchRoom>(
    "/api/watch-together",
    "POST",
    {
      path: mediaPath,
      playMethod,
    },
    true,
  );
}

export async function fetchWatchRoom(
  roomID: string,
  delivery: "direct" | "hls",
): Promise<WatchRoom> {
  const query = delivery === "hls" ? "?delivery=hls" : "";

  return sendJSON<WatchRoom>(`/api/watch-together/${roomID}${query}`, "GET");
}

export async function joinWatchRoom(roomID: string, memberID: string): Promise<WatchRoom> {
  return sendJSON<WatchRoom>(`/api/watch-together/${roomID}/join`, "POST", { memberId: memberID });
}

export async function postWatchPlayhead(
  roomID: string,
  memberID: string,
  playing: boolean,
  positionSeconds: number,
): Promise<WatchPlayhead> {
  return sendJSON<WatchPlayhead>(`/api/watch-together/${roomID}/playhead`, "POST", {
    memberId: memberID,
    playing,
    positionSeconds,
  });
}

export async function endWatchRoom(roomID: string): Promise<void> {
  await sendJSON<void>(`/api/watch-together/${roomID}`, "DELETE", undefined, true);
}

export function leaveWatchRoom(roomID: string, memberID: string): void {
  if (!memberID) {
    return;
  }

  const body = new Blob([JSON.stringify({ memberId: memberID })], { type: "application/json" });
  navigator.sendBeacon(`/api/watch-together/${roomID}/leave`, body);
}

export async function fetchOptionalMe(): Promise<{ id: string } | null> {
  const token = getAccessToken();
  if (!token) {
    return null;
  }

  const response = await fetch("/api/auth/me", {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!response.ok) {
    return null;
  }

  const body = (await response.json()) as { user?: { id?: string } };
  if (!body.user?.id) {
    return null;
  }

  return { id: body.user.id };
}

async function sendJSON<T>(url: string, method: string, body?: unknown, auth = false): Promise<T> {
  const headers = new Headers();
  if (body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  if (auth) {
    const token = getAccessToken();
    if (token) {
      headers.set("Authorization", `Bearer ${token}`);
    }
  }

  const response = await fetch(url, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!response.ok) {
    throw new WatchRoomError(await readError(response), response.status);
  }
  if (response.status === 204) {
    return undefined as T;
  }

  return response.json() as Promise<T>;
}

async function readError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { error?: string };

    return payload.error ?? response.statusText;
  } catch {
    return response.statusText;
  }
}
