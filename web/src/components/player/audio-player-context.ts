import { createContext, useContext } from "react";

import type { AudioPlayMode, AudioQueueItem } from "@/lib/audio-queue";

export type AudioPlayerContextValue = {
  queue: AudioQueueItem[];
  index: number;
  mode: AudioPlayMode;
  playing: boolean;
  currentTime: number;
  duration: number;
  volume: number;
  streamUrl: string | null;
  castUrl: string | null;
  error: string | null;
  current: AudioQueueItem | null;
  playQueue: (items: AudioQueueItem[], startPath: string) => void;
  playPath: (path: string, name?: string) => void;
  togglePlay: () => void;
  playNext: () => void;
  playPrevious: () => void;
  playIndex: (index: number) => void;
  cycleMode: () => void;
  seek: (seconds: number) => void;
  setVolume: (volume: number) => void;
  close: () => void;
  pause: () => void;
};

export const AudioPlayerContext = createContext<AudioPlayerContextValue | null>(null);

export function useAudioPlayer(): AudioPlayerContextValue {
  const value = useContext(AudioPlayerContext);
  if (!value) {
    throw new Error("useAudioPlayer must be used within AudioPlayerProvider");
  }
  return value;
}
