import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { LinkIcon, UsersIcon } from "lucide-react";

import { patchWatchState } from "@/api/watch";
import {
  endWatchRoom,
  fetchOptionalMe,
  fetchWatchRoom,
  joinWatchRoom,
  leaveWatchRoom,
  watchMemberStorageKey,
  WatchRoomError,
} from "@/api/watch-together";
import { AppPreferences } from "@/components/app-preferences";
import { VideoJSPlayer } from "@/components/player/videojs-player";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { absoluteApiUrl } from "@/lib/media-urls";
import { isPlaybackComplete, shouldSaveProgress } from "@/lib/watch-progress";

import { useRoomSync } from "./use-room-sync";

function roomPlaybackMode(playMethod: string | undefined): "direct" | "hls" | null {
  if (!playMethod) {
    return null;
  }

  return playMethod === "directPlay" ? "direct" : "hls";
}

function mediaTitle(mediaPath: string): string {
  const parts = mediaPath.split("/").filter(Boolean);

  return parts.at(-1) ?? mediaPath;
}

export default function WatchTogetherPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { id = "" } = useParams<{ id: string }>();
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const [modeOverride, setModeOverride] = useState<"direct" | "hls" | null>(null);
  const [playerError, setPlayerError] = useState(false);
  const [copied, setCopied] = useState(false);
  const grantRetried = useRef(false);
  const [grantEpoch, setGrantEpoch] = useState(0);

  const meQuery = useQuery({
    queryKey: ["watch-together-me"],
    queryFn: fetchOptionalMe,
    retry: false,
  });
  const joinQuery = useQuery({
    queryKey: ["watch-together-join", id],
    queryFn: async () => {
      const saved = sessionStorage.getItem(watchMemberStorageKey(id)) ?? "";
      const room = await joinWatchRoom(id, saved);
      if (room.memberId) {
        sessionStorage.setItem(watchMemberStorageKey(id), room.memberId);
      }

      return room;
    },
    enabled: Boolean(id),
    retry: false,
  });
  const memberID = joinQuery.data?.memberId ?? "";
  const isHost = Boolean(
    meQuery.data && joinQuery.data && meQuery.data.id === joinQuery.data.hostUserId,
  );
  const localMode = modeOverride ?? roomPlaybackMode(joinQuery.data?.playMethod);

  const roomQuery = useQuery({
    queryKey: ["watch-together", id, localMode, grantEpoch],
    queryFn: () => fetchWatchRoom(id, localMode === "hls" ? "hls" : "direct"),
    enabled: Boolean(id) && localMode !== null && joinQuery.isSuccess,
    retry: false,
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      if (localMode === "hls" && status !== "ready" && status !== "error") {
        return 1000;
      }

      return false;
    },
  });

  const room = roomQuery.data;
  const sync = useRoomSync(id, memberID, video);
  const memberCount = sync.memberCount ?? room?.memberCount ?? joinQuery.data?.memberCount ?? 0;
  const playhead = sync.playhead ?? room?.playhead ?? null;
  const ended =
    sync.closed ||
    (joinQuery.error instanceof WatchRoomError && joinQuery.error.status === 404) ||
    (roomQuery.error instanceof WatchRoomError && roomQuery.error.status === 404);
  const full = joinQuery.error instanceof WatchRoomError && joinQuery.error.status === 409;
  const ready =
    localMode === "direct"
      ? Boolean(room?.streamUrl)
      : room?.status === "ready" && Boolean(room.masterUrl);
  const src =
    localMode === "direct"
      ? absoluteApiUrl(room?.streamUrl ?? "")
      : absoluteApiUrl(room?.masterUrl ?? "");

  useEffect(() => {
    if (!memberID || meQuery.isLoading || isHost || ended) {
      return;
    }

    const leave = () => leaveWatchRoom(id, memberID);
    window.addEventListener("pagehide", leave);

    return () => {
      window.removeEventListener("pagehide", leave);
    };
  }, [memberID, meQuery.isLoading, isHost, ended, id]);

  const hostMediaPath = isHost ? room?.mediaPath : undefined;
  const onProgress = useCallback(
    (positionSeconds: number, durationSeconds: number) => {
      if (!hostMediaPath) {
        return;
      }

      if (isPlaybackComplete(positionSeconds, durationSeconds)) {
        void patchWatchState(hostMediaPath, { positionSeconds, durationSeconds, watched: true });

        return;
      }

      if (!shouldSaveProgress(positionSeconds)) {
        return;
      }

      void patchWatchState(hostMediaPath, { positionSeconds, durationSeconds });
    },
    [hostMediaPath],
  );

  const onGrantExpired = useCallback((expiredSrc: string) => {
    if (!expiredSrc || grantRetried.current) {
      setPlayerError(true);

      return;
    }

    grantRetried.current = true;
    setGrantEpoch((value) => value + 1);
  }, []);

  const copyLink = () => {
    void navigator.clipboard.writeText(window.location.href).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    });
  };

  const endRoom = () => {
    void endWatchRoom(id).then(() => {
      void navigate("/");
    });
  };

  const title = room
    ? mediaTitle(room.mediaPath)
    : joinQuery.data
      ? mediaTitle(joinQuery.data.mediaPath)
      : "";

  return (
    <div className="flex h-svh flex-col">
      <header className="flex h-14 shrink-0 items-center gap-2 border-b px-4 md:h-16 md:px-5">
        <h1 className="min-w-0 truncate text-base font-semibold md:text-lg">
          {title ? title : <Skeleton className="h-6 w-48" />}
        </h1>
        <div className="ml-auto flex shrink-0 items-center gap-1 md:gap-2">
          <span className="text-muted-foreground hidden items-center gap-1 text-sm sm:inline-flex">
            <UsersIcon className="size-4" />
            {t("watchTogether.members", { count: memberCount })}
          </span>
          {isHost ? <span className="text-sm">{t("watchTogether.youHost")}</span> : null}
          {sync.lagSeconds >= 0.5 ? (
            <span className="text-muted-foreground text-sm">
              {t("watchTogether.lag", { seconds: sync.lagSeconds.toFixed(1) })}
            </span>
          ) : null}
          <Button
            variant={localMode === "direct" ? "default" : "outline"}
            onClick={() => setModeOverride("direct")}
          >
            {t("watchTogether.original")}
          </Button>
          <Button
            variant={localMode === "hls" ? "default" : "outline"}
            onClick={() => setModeOverride("hls")}
          >
            {t("watchTogether.adaptive")}
          </Button>
          <Button variant="outline" onClick={copyLink}>
            <LinkIcon data-icon="inline-start" />
            {copied ? t("watchTogether.copied") : t("watchTogether.copyLink")}
          </Button>
          {isHost ? (
            <Button variant="outline" onClick={endRoom}>
              {t("watchTogether.end")}
            </Button>
          ) : null}
          <AppPreferences />
        </div>
      </header>
      <div className="relative min-h-0 flex-1 bg-black">
        {ended ? (
          <RoomMessage title={t("watchTogether.ended")} />
        ) : full ? (
          <RoomMessage title={t("watchTogether.full")} />
        ) : playerError || room?.status === "error" ? (
          <RoomMessage title={t("player.transcodeError")} />
        ) : ready && src ? (
          <VideoJSPlayer
            className="h-full w-full"
            src={src}
            playbackMode={localMode === "direct" ? "direct" : "hls"}
            resumeAtSeconds={playhead?.positionSeconds}
            autoPlay={Boolean(playhead?.playing)}
            onVideoElement={setVideo}
            onGrantExpired={onGrantExpired}
            onError={() => setPlayerError(true)}
            onProgress={isHost ? onProgress : undefined}
          />
        ) : (
          <RoomMessage
            title={t("player.preparingTitle")}
            description={t("player.preparingDescription")}
          />
        )}
      </div>
    </div>
  );
}

function RoomMessage({ title, description }: { title: string; description?: string }) {
  return (
    <div className="flex h-full items-center justify-center p-6">
      <Alert className="max-w-md">
        <AlertTitle>{title}</AlertTitle>
        {description ? <AlertDescription>{description}</AlertDescription> : null}
      </Alert>
    </div>
  );
}
