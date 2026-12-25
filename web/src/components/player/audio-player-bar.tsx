import { useState, type ReactNode } from "react";
import { CastButton } from "@videojs/react";
import { useTranslation } from "react-i18next";
import {
  CastIcon,
  DownloadIcon,
  HeartIcon,
  ListMusicIcon,
  ListOrderedIcon,
  MicVocalIcon,
  MusicIcon,
  PauseIcon,
  PlayIcon,
  RepeatIcon,
  Share2Icon,
  ShuffleIcon,
  SkipBackIcon,
  SkipForwardIcon,
  XIcon,
} from "lucide-react";

import { useAudioPlayer } from "@/components/player/audio-player-context";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useIsMobile } from "@/hooks/use-mobile";
import { audioTitle, formatPlaybackTime, type AudioPlayMode } from "@/lib/audio-queue";
import { authenticatedMediaUrl, mediaActionsForPath } from "@/lib/media-urls";
import { cn } from "@/lib/utils";

function modeLabel(mode: AudioPlayMode, t: (key: string) => string): string {
  if (mode === "repeat") {
    return t("player.repeat");
  }
  if (mode === "random") {
    return t("player.random");
  }
  return t("player.sequential");
}

function ModeIcon({ mode }: { mode: AudioPlayMode }) {
  if (mode === "repeat") {
    return <RepeatIcon />;
  }
  if (mode === "random") {
    return <ShuffleIcon />;
  }
  return <ListOrderedIcon />;
}

function IconAction({
  label,
  disabled,
  onClick,
  children,
}: {
  label: string;
  disabled?: boolean;
  onClick?: () => void;
  children: ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-8 md:size-9"
          aria-label={label}
          disabled={disabled}
          onClick={onClick}
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent sideOffset={6}>{label}</TooltipContent>
    </Tooltip>
  );
}

function AudioCastButton() {
  const { t } = useTranslation();
  return (
    <CastButton
      label={t("player.chromecast")}
      className="inline-flex size-8 items-center justify-center rounded-md hover:bg-muted md:size-9"
      render={(props) => (
        <button type="button" {...props}>
          <CastIcon />
        </button>
      )}
    />
  );
}

function SeekBar({
  currentTime,
  duration,
  onSeek,
  compact,
}: {
  currentTime: number;
  duration: number;
  onSeek: (seconds: number) => void;
  compact?: boolean;
}) {
  const { t } = useTranslation();
  const max = duration > 0 ? duration : 0;
  return (
    <input
      type="range"
      min={0}
      max={max || 0}
      step={0.1}
      value={Math.min(currentTime, max || 0)}
      aria-label={t("player.seek")}
      disabled={max <= 0}
      className={cn("w-full accent-primary", compact ? "h-1" : "h-2")}
      onChange={(event) => onSeek(Number(event.target.value))}
    />
  );
}

function QueueList({ onPick }: { onPick: (index: number) => void }) {
  const { t } = useTranslation();
  const { queue, index } = useAudioPlayer();

  return (
    <ul className="flex flex-col gap-1">
      {queue.map((item, itemIndex) => (
        <li key={`${item.path}-${itemIndex}`}>
          <button
            type="button"
            className={cn(
              "flex w-full items-center gap-3 rounded-md px-2 py-2 text-left hover:bg-muted",
              itemIndex === index ? "bg-muted" : "",
            )}
            onClick={() => onPick(itemIndex)}
          >
            <span className="flex size-10 shrink-0 items-center justify-center rounded-md bg-muted">
              <MusicIcon />
            </span>
            <span className="min-w-0 flex-1">
              <span className="block truncate font-medium">{audioTitle(item.name)}</span>
              <span className="block truncate text-sm text-muted-foreground">
                {item.folder || t("player.unknownFolder")}
              </span>
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}

export function AudioPlayerBar() {
  const { t } = useTranslation();
  const isMobile = useIsMobile();
  const player = useAudioPlayer();
  const [queueOpen, setQueueOpen] = useState(false);

  if (!player.current) {
    return null;
  }

  const title = audioTitle(player.current.name);
  const subtitle = player.current.folder || t("player.unknownFolder");
  const download = authenticatedMediaUrl(mediaActionsForPath(player.current.path).download);

  const transport = (
    <div className="flex items-center gap-0.5">
      <IconAction label={modeLabel(player.mode, t)} onClick={player.cycleMode}>
        <ModeIcon mode={player.mode} />
      </IconAction>
      <IconAction label={t("player.previous")} onClick={player.playPrevious}>
        <SkipBackIcon />
      </IconAction>
      <IconAction
        label={player.playing ? t("player.pause") : t("player.play")}
        onClick={player.togglePlay}
      >
        {player.playing ? <PauseIcon /> : <PlayIcon />}
      </IconAction>
      <IconAction label={t("player.next")} onClick={player.playNext}>
        <SkipForwardIcon />
      </IconAction>
      <AudioCastButton />
    </div>
  );

  const placeholders = (
    <div className="flex items-center gap-0.5">
      <IconAction label={t("player.favorite")} disabled>
        <HeartIcon />
      </IconAction>
      <IconAction label={t("player.lyrics")} disabled>
        <MicVocalIcon />
      </IconAction>
      <IconAction label={t("player.share")} disabled>
        <Share2Icon />
      </IconAction>
    </div>
  );

  return (
    <>
      <div className="sticky bottom-0 z-20 border-t bg-background">
        {isMobile ? (
          <SeekBar
            compact
            currentTime={player.currentTime}
            duration={player.duration}
            onSeek={player.seek}
          />
        ) : null}
        <div className="flex items-center gap-2 px-3 py-2 md:gap-3 md:px-4">
          <button
            type="button"
            className="flex min-w-0 flex-1 items-center gap-2 text-left md:gap-3"
            onClick={() => setQueueOpen(true)}
          >
            <span className="flex size-10 shrink-0 items-center justify-center rounded-md bg-muted md:size-12">
              <MusicIcon />
            </span>
            <span className="min-w-0">
              <span className="block truncate text-sm font-medium md:text-base">{title}</span>
              <span className="block truncate text-xs text-muted-foreground md:text-sm">
                {subtitle}
              </span>
              {player.error ? (
                <span className="block truncate text-xs text-destructive">
                  {t("player.loadError")}
                </span>
              ) : null}
            </span>
          </button>
          {transport}
          {isMobile ? null : (
            <>
              <div className="hidden min-w-40 flex-1 items-center gap-2 md:flex">
                <span className="w-10 text-right text-xs text-muted-foreground">
                  {formatPlaybackTime(player.currentTime)}
                </span>
                <SeekBar
                  currentTime={player.currentTime}
                  duration={player.duration}
                  onSeek={player.seek}
                />
                <span className="w-10 text-xs text-muted-foreground">
                  {formatPlaybackTime(player.duration)}
                </span>
              </div>
              <label className="hidden items-center gap-2 lg:flex">
                <span className="sr-only">{t("player.volume")}</span>
                <input
                  type="range"
                  min={0}
                  max={1}
                  step={0.05}
                  value={player.volume}
                  aria-label={t("player.volume")}
                  className="h-2 w-20 accent-primary"
                  onChange={(event) => player.setVolume(Number(event.target.value))}
                />
              </label>
              <IconAction label={t("player.queue")} onClick={() => setQueueOpen(true)}>
                <ListMusicIcon />
              </IconAction>
              {placeholders}
            </>
          )}
          <IconAction label={t("player.closePlayer")} onClick={player.close}>
            <XIcon />
          </IconAction>
        </div>
      </div>
      <Sheet open={queueOpen} onOpenChange={setQueueOpen}>
        <SheetContent
          side={isMobile ? "bottom" : "right"}
          className="max-h-[80svh] overflow-y-auto"
        >
          <SheetHeader>
            <SheetTitle>{t("player.queue")}</SheetTitle>
            <SheetDescription>{title}</SheetDescription>
          </SheetHeader>
          <div className="flex flex-col gap-3 px-4 pb-4">
            {isMobile ? (
              <>
                <div className="flex items-center justify-center">{transport}</div>
                {placeholders}
                <Button asChild variant="outline">
                  <a href={download} download={player.current.name}>
                    <DownloadIcon data-icon="inline-start" />
                    {t("player.download")}
                  </a>
                </Button>
              </>
            ) : (
              <Button asChild variant="outline">
                <a href={download} download={player.current.name}>
                  <DownloadIcon data-icon="inline-start" />
                  {t("player.download")}
                </a>
              </Button>
            )}
            <QueueList
              onPick={(nextIndex) => {
                player.playIndex(nextIndex);
              }}
            />
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
