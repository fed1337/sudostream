import { useEffect, useRef, useState } from "react";

import { postWatchPlayhead, type WatchPlayhead } from "@/api/watch-together";

/** One HLS segment (transcode.SegmentTargetSeconds). Seek only past this drift. */
const SEGMENT_LENGTH_SECONDS = 6;
const ECHO_SECONDS = 1;

/** Hide the apart label while playback is within a second of the shared playhead. */
export const LAG_VISIBLE_SECONDS = 1;

function playheadLagSeconds(
  currentTime: number,
  head: WatchPlayhead,
  heardAtMs: number,
  nowMs: number,
): number {
  let expected = head.positionSeconds;
  if (head.playing) {
    expected += Math.max(0, (nowMs - heardAtMs) / 1000);
  }

  return Math.abs(currentTime - expected);
}

export function useRoomSync(roomID: string, memberID: string, video: HTMLVideoElement | null) {
  const [playhead, setPlayhead] = useState<WatchPlayhead | null>(null);
  const [memberCount, setMemberCount] = useState<number | null>(null);
  const [closed, setClosed] = useState(false);
  const [lagSeconds, setLagSeconds] = useState(0);
  const serverHead = useRef<WatchPlayhead | null>(null);
  const heardAt = useRef(0);
  const lastApplied = useRef(0);
  const primed = useRef(false);
  const sendEnabled = useRef(false);

  useEffect(() => {
    if (!roomID) {
      return;
    }

    const source = new EventSource(`/api/watch-together/${roomID}/events`);
    const onPlayhead = (event: MessageEvent<string>) => {
      const next = JSON.parse(event.data) as WatchPlayhead;
      serverHead.current = next;
      heardAt.current = Date.now();
      setPlayhead(next);
    };
    const onMembers = (event: MessageEvent<string>) => {
      const payload = JSON.parse(event.data) as { memberCount?: number };
      if (typeof payload.memberCount === "number") {
        setMemberCount(payload.memberCount);
      }
    };
    const onClosed = () => setClosed(true);
    source.addEventListener("playhead", onPlayhead);
    source.addEventListener("members", onMembers);
    source.addEventListener("closed", onClosed);

    return () => {
      source.close();
    };
  }, [roomID]);

  useEffect(() => {
    if (!video || !playhead) {
      return;
    }

    const first = !primed.current;
    if (!first && playhead.seq === lastApplied.current) {
      return;
    }

    primed.current = true;
    lastApplied.current = playhead.seq;
    const drift = Math.abs(video.currentTime - playhead.positionSeconds);
    if ((first || drift > SEGMENT_LENGTH_SECONDS) && playhead.positionSeconds > 0) {
      video.currentTime = playhead.positionSeconds;
    }
    if (playhead.playing && video.paused) {
      void video.play();
    } else if (!playhead.playing && !video.paused) {
      video.pause();
    }
  }, [video, playhead]);

  useEffect(() => {
    if (!video) {
      return;
    }

    sendEnabled.current = false;
    primed.current = false;
    const arm = () => {
      window.setTimeout(() => {
        sendEnabled.current = true;
      }, 500);
    };
    if (video.readyState >= 1) {
      arm();
    } else {
      video.addEventListener("loadedmetadata", arm, { once: true });
    }

    return () => {
      sendEnabled.current = false;
    };
  }, [video]);

  useEffect(() => {
    if (!video || !roomID || !memberID) {
      return;
    }

    const send = () => {
      if (!sendEnabled.current) {
        return;
      }

      const playing = !video.paused && !video.ended;
      const server = serverHead.current;
      if (
        server &&
        playing === server.playing &&
        Math.abs(video.currentTime - server.positionSeconds) <= ECHO_SECONDS
      ) {
        return;
      }

      void postWatchPlayhead(roomID, memberID, playing, video.currentTime).then((head) => {
        serverHead.current = head;
        heardAt.current = Date.now();
        lastApplied.current = head.seq;
        setPlayhead(head);
      });
    };
    const onTime = () => {
      const server = serverHead.current;
      if (!server) {
        return;
      }

      setLagSeconds(playheadLagSeconds(video.currentTime, server, heardAt.current, Date.now()));
    };

    video.addEventListener("play", send);
    video.addEventListener("pause", send);
    video.addEventListener("seeked", send);
    video.addEventListener("timeupdate", onTime);

    return () => {
      video.removeEventListener("play", send);
      video.removeEventListener("pause", send);
      video.removeEventListener("seeked", send);
      video.removeEventListener("timeupdate", onTime);
    };
  }, [video, roomID, memberID]);

  return { playhead, memberCount, closed, lagSeconds };
}
