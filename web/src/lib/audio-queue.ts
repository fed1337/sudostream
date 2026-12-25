import type { MediaItem } from "@/api/media";
import { isAudioFilename } from "@/lib/media-urls";

export type AudioPlayMode = "sequential" | "repeat" | "random";

export type AudioQueueItem = {
  path: string;
  name: string;
  folder: string;
};

export function audioTitle(name: string): string {
  const dot = name.lastIndexOf(".");
  if (dot <= 0) {
    return name;
  }
  return name.slice(0, dot);
}

export function parentFolderName(path: string): string {
  const parts = path.replace(/^\/+/, "").split("/").filter(Boolean);
  if (parts.length < 2) {
    return "";
  }
  return parts[parts.length - 2] ?? "";
}

export function isAudioItem(item: MediaItem): boolean {
  if (item.isDir || item.kind === "folder") {
    return false;
  }
  if (item.kind === "audio") {
    return true;
  }
  return isAudioFilename(item.name ?? item.path ?? "");
}

export function queueItemFromPath(path: string, name?: string): AudioQueueItem {
  const trimmed = path.replace(/^\/+/, "");
  const fileName = name ?? trimmed.split("/").pop() ?? trimmed;
  return {
    path: trimmed,
    name: fileName,
    folder: parentFolderName(trimmed),
  };
}

export function queueItemFromMedia(item: MediaItem): AudioQueueItem | null {
  if (!item.path || !isAudioItem(item)) {
    return null;
  }
  return queueItemFromPath(item.path, item.name);
}

export function buildAudioQueue(
  opened: MediaItem,
  pageItems: MediaItem[],
  selectedItems: MediaItem[],
): AudioQueueItem[] {
  const openedPath = opened.path ?? "";
  const selectedAudio = selectedItems
    .map(queueItemFromMedia)
    .filter((item): item is AudioQueueItem => item !== null);
  const openedSelected = selectedAudio.some((item) => item.path === openedPath.replace(/^\/+/, ""));
  const source = openedSelected && selectedAudio.length > 1 ? selectedItems : pageItems;
  return source.map(queueItemFromMedia).filter((item): item is AudioQueueItem => item !== null);
}

export function nextPlayMode(mode: AudioPlayMode): AudioPlayMode {
  if (mode === "sequential") {
    return "repeat";
  }
  if (mode === "repeat") {
    return "random";
  }
  return "sequential";
}

export function shuffleQueueOrder(length: number, currentIndex: number): number[] {
  const rest: number[] = [];
  for (let index = 0; index < length; index += 1) {
    if (index !== currentIndex) {
      rest.push(index);
    }
  }
  for (let index = rest.length - 1; index > 0; index -= 1) {
    const swap = Math.floor(Math.random() * (index + 1));
    const current = rest[index] ?? 0;
    rest[index] = rest[swap] ?? 0;
    rest[swap] = current;
  }
  return [currentIndex, ...rest];
}

export function formatPlaybackTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) {
    return "0:00";
  }
  const whole = Math.floor(seconds);
  const mins = Math.floor(whole / 60);
  const secs = whole % 60;
  return `${mins}:${secs.toString().padStart(2, "0")}`;
}
