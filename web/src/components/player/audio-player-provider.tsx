import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Audio, AudioPlayer } from "@videojs/react/audio";
import { GoogleCast } from "@videojs/react/extensions/google-cast";

import { fetchPlayback } from "@/api/playback";
import {
  AudioPlayerContext,
  type AudioPlayerContextValue,
} from "@/components/player/audio-player-context";
import {
  nextPlayMode,
  queueItemFromPath,
  shuffleQueueOrder,
  type AudioPlayMode,
  type AudioQueueItem,
} from "@/lib/audio-queue";
import { buildDeviceProfile } from "@/lib/device-profile";
import { absoluteApiUrl, castMediaUrl } from "@/lib/media-urls";

export function AudioPlayerProvider({ children }: { children: ReactNode }) {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const remintedRef = useRef(false);
  const [queue, setQueue] = useState<AudioQueueItem[]>([]);
  const [index, setIndex] = useState(0);
  const [mode, setMode] = useState<AudioPlayMode>("sequential");
  const [order, setOrder] = useState<number[]>([]);
  const [playing, setPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [volume, setVolumeState] = useState(1);
  const [streamUrl, setStreamUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const current = queue[index] ?? null;
  const castUrl = streamUrl ? castMediaUrl(streamUrl) : null;

  const loadTrack = useCallback(async (item: AudioQueueItem) => {
    remintedRef.current = false;
    setError(null);
    setStreamUrl(null);
    setCurrentTime(0);
    setDuration(0);
    try {
      const playback = await fetchPlayback(item.path, {
        transcode: false,
        deviceProfile: buildDeviceProfile(),
      });
      if (playback.playMethod !== "directPlay" || !playback.streamUrl) {
        setError(playback.error ?? "playback negotiate failed");
        return;
      }
      setStreamUrl(absoluteApiUrl(playback.streamUrl));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "playback negotiate failed");
    }
  }, []);

  const playQueue = useCallback(
    (items: AudioQueueItem[], startPath: string) => {
      if (items.length === 0) {
        return;
      }
      const trimmed = startPath.replace(/^\/+/, "");
      const startIndex = Math.max(
        0,
        items.findIndex((item) => item.path === trimmed),
      );
      setQueue(items);
      setIndex(startIndex);
      setOrder(
        mode === "random" ? shuffleQueueOrder(items.length, startIndex) : items.map((_, i) => i),
      );
      const start = items[startIndex];
      if (start) {
        void loadTrack(start);
      }
    },
    [loadTrack, mode],
  );

  const playPath = useCallback(
    (path: string, name?: string) => {
      playQueue([queueItemFromPath(path, name)], path);
    },
    [playQueue],
  );

  const playIndex = useCallback(
    (nextIndex: number) => {
      const item = queue[nextIndex];
      if (!item) {
        return;
      }
      setIndex(nextIndex);
      if (mode === "random") {
        setOrder(shuffleQueueOrder(queue.length, nextIndex));
      }
      void loadTrack(item);
    },
    [loadTrack, mode, queue],
  );

  const playNext = useCallback(() => {
    if (queue.length === 0) {
      return;
    }
    if (mode === "random") {
      const position = order.indexOf(index);
      const nextIndex = order[position + 1];
      if (nextIndex === undefined) {
        audioRef.current?.pause();
        setPlaying(false);
        return;
      }
      playIndex(nextIndex);
      return;
    }
    if (index >= queue.length - 1) {
      audioRef.current?.pause();
      setPlaying(false);
      return;
    }
    playIndex(index + 1);
  }, [index, mode, order, playIndex, queue.length]);

  const playPrevious = useCallback(() => {
    const audio = audioRef.current;
    if (audio && audio.currentTime > 3) {
      audio.currentTime = 0;
      setCurrentTime(0);
      return;
    }
    if (mode === "random") {
      const position = order.indexOf(index);
      const previousIndex = order[position - 1];
      if (previousIndex === undefined) {
        if (audio) {
          audio.currentTime = 0;
        }
        setCurrentTime(0);
        return;
      }
      playIndex(previousIndex);
      return;
    }
    if (index <= 0) {
      if (audio) {
        audio.currentTime = 0;
      }
      setCurrentTime(0);
      return;
    }
    playIndex(index - 1);
  }, [index, mode, order, playIndex]);

  const togglePlay = useCallback(() => {
    const audio = audioRef.current;
    if (!audio || !streamUrl) {
      return;
    }
    if (audio.paused) {
      void audio.play().catch(() => {
        setPlaying(false);
      });
      return;
    }
    audio.pause();
  }, [streamUrl]);

  const cycleMode = useCallback(() => {
    setMode((currentMode) => {
      const next = nextPlayMode(currentMode);
      if (next === "random") {
        setOrder(shuffleQueueOrder(queue.length, index));
      } else {
        setOrder(queue.map((_, itemIndex) => itemIndex));
      }
      return next;
    });
  }, [index, queue]);

  const seek = useCallback((seconds: number) => {
    const audio = audioRef.current;
    if (!audio) {
      return;
    }
    audio.currentTime = seconds;
    setCurrentTime(seconds);
  }, []);

  const setVolume = useCallback((next: number) => {
    const clamped = Math.min(1, Math.max(0, next));
    setVolumeState(clamped);
    if (audioRef.current) {
      audioRef.current.volume = clamped;
    }
  }, []);

  const close = useCallback(() => {
    audioRef.current?.pause();
    setQueue([]);
    setIndex(0);
    setOrder([]);
    setPlaying(false);
    setCurrentTime(0);
    setDuration(0);
    setStreamUrl(null);
    setError(null);
  }, []);

  const pause = useCallback(() => {
    audioRef.current?.pause();
  }, []);

  useEffect(() => {
    const audio = audioRef.current;
    if (!audio || !streamUrl) {
      return;
    }
    audio.volume = volume;
    void audio.play().catch(() => {
      setPlaying(false);
    });
  }, [streamUrl, volume]);

  const value = useMemo<AudioPlayerContextValue>(
    () => ({
      queue,
      index,
      mode,
      playing,
      currentTime,
      duration,
      volume,
      streamUrl,
      castUrl,
      error,
      current,
      playQueue,
      playPath,
      togglePlay,
      playNext,
      playPrevious,
      playIndex,
      cycleMode,
      seek,
      setVolume,
      close,
      pause,
    }),
    [
      queue,
      index,
      mode,
      playing,
      currentTime,
      duration,
      volume,
      streamUrl,
      castUrl,
      error,
      current,
      playQueue,
      playPath,
      togglePlay,
      playNext,
      playPrevious,
      playIndex,
      cycleMode,
      seek,
      setVolume,
      close,
      pause,
    ],
  );

  return (
    <AudioPlayerContext.Provider value={value}>
      <AudioPlayer>
        {children}
        <Audio
          ref={audioRef}
          src={streamUrl ?? undefined}
          preload="metadata"
          className="pointer-events-none absolute h-0 w-0 opacity-0"
          onPlay={() => setPlaying(true)}
          onPause={() => setPlaying(false)}
          onTimeUpdate={(event) => setCurrentTime(event.currentTarget.currentTime)}
          onDurationChange={(event) => setDuration(event.currentTarget.duration || 0)}
          onEnded={() => {
            if (mode === "repeat") {
              const audio = audioRef.current;
              if (audio) {
                audio.currentTime = 0;
                void audio.play().catch(() => setPlaying(false));
              }
              return;
            }
            playNext();
          }}
          onError={() => {
            if (!streamUrl) {
              return;
            }
            if (!current || remintedRef.current) {
              setError("playback failed");
              setPlaying(false);
              return;
            }
            remintedRef.current = true;
            void loadTrack(current);
          }}
        />
        {castUrl ? <GoogleCast src={castUrl} /> : <GoogleCast />}
      </AudioPlayer>
    </AudioPlayerContext.Provider>
  );
}
