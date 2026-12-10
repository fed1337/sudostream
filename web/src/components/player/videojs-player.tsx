import "@videojs/react/video/skin.css";

import { Container, createPlayer } from "@videojs/react";
import { I18nProvider } from "@videojs/react/i18n";
import { GoogleCast } from "@videojs/react/extensions/google-cast";
import { HlsJsVideo } from "@videojs/react/media/hlsjs-video";
import { Video, VideoSkin, videoFeatures } from "@videojs/react/video";
import { useCallback, useEffect, useMemo, useRef, useState, type SyntheticEvent } from "react";
import { useTranslation } from "react-i18next";

import { SeriesPlayerChrome } from "@/components/player/series-player-chrome";
import { SkipIntroAction } from "@/components/player/skip-intro-action";
import { usePlayerControlsVisible } from "@/components/player/use-player-controls-visible";
import { PlaybackResumeLoader } from "@/components/player/playback-resume-loader";
import { PlaybackProgressSaver } from "@/components/player/playback-progress-saver";
import { createHlsAuthXhrSetup } from "@/lib/hls-auth-config";
import { localeCode } from "@/lib/i18n";
import { chaptersToWebVTT } from "@/lib/chapters-vtt";
import { castMediaUrl, isPlayGrantUrl, withAccessToken } from "@/lib/media-urls";
import type { SeriesEpisodeOption } from "@/lib/series-nav";
import type { SkipIntroSegment } from "@/lib/skip-intro";
import {
  applySubtitlePreferenceToTracks,
  isSubtitleKind,
  normalizeSubtitleMode,
  resolveSubtitlePreference,
  type SubtitleMode,
} from "@/lib/subtitle-preferences";
import { cn } from "@/lib/utils";

import "./videojs-player.css";

const { Player } = createPlayer({ features: videoFeatures });

type ChapterCue = {
  startSeconds: number;
  endSeconds: number;
  title: string;
};

type SeriesChrome = {
  mediaPath: string;
  season: number;
  episode: number;
  showName: string;
  menuSeason: number;
  menuEpisodes: SeriesEpisodeOption[];
  navEpisodes: SeriesEpisodeOption[];
  catalogSeasons?: number[];
  seasonsLoading?: boolean;
  catalogSeasonsLoading?: boolean;
  onBrowseSeason: (season: number) => void;
  onSelectEpisode: (path: string, options?: { autoPlay?: boolean }) => void;
};

type VideoJSPlayerProps = {
  src: string;
  /** Progressive file (Direct Play) vs HLS master. */
  playbackMode?: "hls" | "direct";
  resumeAtSeconds?: number;
  /** Start playback once ready (auto-next / silent resume). */
  autoPlay?: boolean;
  className?: string;
  onError?: () => void;
  onEnded?: () => void;
  onProgress?: (positionSeconds: number, durationSeconds: number) => void;
  onHlsAuthFailure?: () => void | Promise<void>;
  /** Play-grant URL returned 404. Parent mints a new grant once, then surfaces an error. */
  onGrantExpired?: (src: string) => void;
  /** The underlying media element, for a parent that syncs play and pause. */
  onVideoElement?: (element: HTMLVideoElement | null) => void;
  providerSubtitleTracks?: Array<{ lang: string; label: string; url: string }>;
  userSubtitleTrack?: { lang: string; label: string; url: string } | null;
  chapters?: ChapterCue[];
  skipIntro?: SkipIntroSegment | null;
  autoSkipIntro?: boolean;
  autoNextEpisode?: boolean;
  /** off = file default; forceOff = hide captions; prefer = language priority with file fallback. */
  subtitleMode?: SubtitleMode;
  /** Preferred subtitle languages (priority order); used when subtitleMode is prefer. */
  subtitleLanguages?: string[];
  seriesChrome?: SeriesChrome | null;
  onUploadSubtitle?: (file: File) => Promise<void>;
  uploadBusy?: boolean;
};

type HlsAuthHandlers = {
  auth?: VideoJSPlayerProps["onHlsAuthFailure"];
  grant?: VideoJSPlayerProps["onGrantExpired"];
};

const hlsAuthBySetup = new WeakMap<ReturnType<typeof createHlsAuthXhrSetup>, HlsAuthHandlers>();

function createStableHlsXhrSetup() {
  const handlers: HlsAuthHandlers = {};
  const setup = createHlsAuthXhrSetup(
    () => {
      void handlers.auth?.();
    },
    (expiredSrc) => {
      handlers.grant?.(expiredSrc);
    },
  );
  hlsAuthBySetup.set(setup, handlers);

  return setup;
}

/**
 * HLS or Direct Play + stock VideoSkin (including native quality on HLS).
 * Series Menus / Next / Dialog and subtitle upload sit in Container beside the skin.
 */
export function VideoJSPlayer({
  src,
  playbackMode = "hls",
  resumeAtSeconds,
  autoPlay = false,
  className,
  onError,
  onEnded,
  onProgress,
  onHlsAuthFailure,
  onGrantExpired,
  onVideoElement,
  providerSubtitleTracks,
  userSubtitleTrack,
  chapters,
  skipIntro,
  autoSkipIntro = false,
  autoNextEpisode = false,
  subtitleMode = "off",
  subtitleLanguages = [],
  seriesChrome,
  onUploadSubtitle,
  uploadBusy,
}: VideoJSPlayerProps) {
  const { i18n } = useTranslation();
  const [videoEl, setVideoEl] = useState<HTMLVideoElement | null>(null);
  const [startPosition] = useState(resumeAtSeconds);
  const isDirect = playbackMode === "direct";
  const resolvedSubtitleMode = normalizeSubtitleMode(subtitleMode);
  const preferredSubtitleLanguages = useMemo(
    () => subtitleLanguages.map((code) => code.trim().toLowerCase()).filter(Boolean),
    [subtitleLanguages],
  );

  useEffect(() => {
    onVideoElement?.(videoEl);

    return () => onVideoElement?.(null);
  }, [videoEl, onVideoElement]);

  const handleError = useCallback(
    (event: SyntheticEvent<HTMLVideoElement>) => {
      // A seek cancels the in-flight playlist request. That abort is not an expired grant.
      if (event.currentTarget.error?.code === MediaError.MEDIA_ERR_ABORTED) {
        return;
      }

      if (isPlayGrantUrl(src) && onGrantExpired) {
        onGrantExpired(src);

        return;
      }

      onError?.();
    },
    [onError, onGrantExpired, src],
  );

  // The hls.js engine config is compared structurally, and a function is equal only by
  // identity. A new xhrSetup on each render destroys the engine, aborts master.m3u8,
  // and starts again from startPosition.
  const [xhrSetup] = useState(createStableHlsXhrSetup);
  useEffect(() => {
    const handlers = hlsAuthBySetup.get(xhrSetup);
    if (!handlers) {
      return;
    }

    handlers.auth = onHlsAuthFailure;
    handlers.grant = onGrantExpired;
  });

  const hlsSource = useMemo(() => {
    return {
      src,
      engine: {
        hlsJs: {
          preferManagedMediaSource: false,
          renderTextTracksNatively: true,
          // Auto = original-first: start from a high bandwidth estimate so firstAutoLevel
          // prefers the source/top rung; stock ABR may still down-switch under Auto only.
          // Manual quality picks pin via videoRenditions.selectedIndex → hls.js nextLevel.
          abrEwmaDefaultEstimate: 40_000_000,
          abrEwmaDefaultEstimateMax: 50_000_000,
          capLevelToPlayerSize: false,
          capLevelOnFPSDrop: false,
          ...(startPosition !== undefined && startPosition > 0 ? { startPosition } : {}),
          xhrSetup,
        },
      },
    };
  }, [src, startPosition, xhrSetup]);

  useEffect(() => {
    if (!videoEl || !onEnded) {
      return;
    }

    videoEl.addEventListener("ended", onEnded);

    return () => {
      videoEl.removeEventListener("ended", onEnded);
    };
  }, [onEnded, videoEl]);

  useEffect(() => {
    if (!videoEl) {
      return;
    }

    const created: HTMLTrackElement[] = [];
    const attach = (track: { lang: string; label: string; url: string }) => {
      const el = document.createElement("track");
      el.kind = "subtitles";
      el.label = track.label || track.lang;
      el.srclang = track.lang;
      el.src = withAccessToken(track.url);
      // Selection is applied by subtitle preference effect (not HTML default).
      el.default = false;
      videoEl.appendChild(el);
      created.push(el);
    };

    if (userSubtitleTrack) {
      attach(userSubtitleTrack);
    }
    for (const track of providerSubtitleTracks ?? []) {
      attach(track);
    }

    return () => {
      for (const el of created) {
        el.remove();
      }
    };
  }, [videoEl, providerSubtitleTracks, userSubtitleTrack]);

  useEffect(() => {
    if (!videoEl) {
      return;
    }

    const apply = () => {
      const trackLanguages: string[] = [];
      for (let index = 0; index < videoEl.textTracks.length; index += 1) {
        const track = videoEl.textTracks[index];
        if (track && isSubtitleKind(track.kind)) {
          trackLanguages.push(track.language);
        }
      }
      const decision = resolveSubtitlePreference({
        mode: resolvedSubtitleMode,
        preferredLanguages: preferredSubtitleLanguages,
        trackLanguages,
      });
      applySubtitlePreferenceToTracks(videoEl.textTracks, decision);
    };

    apply();
    videoEl.textTracks.addEventListener("addtrack", apply);

    return () => {
      videoEl.textTracks.removeEventListener("addtrack", apply);
    };
  }, [
    videoEl,
    resolvedSubtitleMode,
    preferredSubtitleLanguages,
    providerSubtitleTracks,
    userSubtitleTrack,
  ]);

  useEffect(() => {
    if (!videoEl || !chapters?.length) {
      return;
    }

    const blob = new Blob([chaptersToWebVTT(chapters)], { type: "text/vtt" });
    const url = URL.createObjectURL(blob);
    const el = document.createElement("track");
    el.kind = "chapters";
    el.label = "Chapters";
    el.src = url;
    el.default = true;
    videoEl.appendChild(el);

    return () => {
      el.remove();
      URL.revokeObjectURL(url);
    };
  }, [videoEl, chapters]);

  const showStandaloneUpload = Boolean(onUploadSubtitle) && !seriesChrome;
  const castSrc = castMediaUrl(src);
  const mediaSrc = isDirect ? castSrc : src;

  return (
    <div className={className ? `sudostream-video-player ${className}` : "sudostream-video-player"}>
      <Player key={`${playbackMode}:${src}`}>
        <I18nProvider locale={localeCode(i18n.resolvedLanguage ?? i18n.language)}>
          <Container className="sudostream-player-container">
            <VideoSkin className="h-full w-full">
              {isDirect ? (
                <Video ref={setVideoEl} src={mediaSrc} playsInline onError={handleError} />
              ) : (
                <HlsJsVideo ref={setVideoEl} source={hlsSource} playsInline onError={handleError} />
              )}
            </VideoSkin>
            {seriesChrome ? (
              <SeriesPlayerChrome
                mediaPath={seriesChrome.mediaPath}
                currentSeason={seriesChrome.season}
                currentEpisode={seriesChrome.episode}
                showName={seriesChrome.showName}
                menuSeason={seriesChrome.menuSeason}
                menuEpisodes={seriesChrome.menuEpisodes}
                navEpisodes={seriesChrome.navEpisodes}
                catalogSeasons={seriesChrome.catalogSeasons}
                seasonsLoading={seriesChrome.seasonsLoading}
                catalogSeasonsLoading={seriesChrome.catalogSeasonsLoading}
                onBrowseSeason={seriesChrome.onBrowseSeason}
                onSelectEpisode={seriesChrome.onSelectEpisode}
                onUploadSubtitle={onUploadSubtitle}
                uploadBusy={uploadBusy}
                skipIntro={skipIntro}
                autoSkipIntro={autoSkipIntro}
                autoNextEpisode={autoNextEpisode}
              />
            ) : null}
            {skipIntro && !seriesChrome ? (
              <div className="sudostream-series-chrome__actions">
                <SkipIntroAction
                  key={`${skipIntro.startMs}-${skipIntro.endMs}`}
                  segment={skipIntro}
                  autoSkip={autoSkipIntro}
                />
              </div>
            ) : null}
            {showStandaloneUpload ? (
              <StandaloneSubtitleUpload
                onUploadSubtitle={onUploadSubtitle!}
                uploadBusy={uploadBusy}
              />
            ) : null}
            <GoogleCast src={castSrc} />
            <PlaybackResumeLoader
              resumeAtSeconds={resumeAtSeconds}
              autoPlay={autoPlay}
              resumeKey={src}
            />
            {onProgress ? <PlaybackProgressSaver video={videoEl} onProgress={onProgress} /> : null}
          </Container>
        </I18nProvider>
      </Player>
    </div>
  );
}

function StandaloneSubtitleUpload({
  onUploadSubtitle,
  uploadBusy,
}: {
  onUploadSubtitle: (file: File) => Promise<void>;
  uploadBusy?: boolean;
}) {
  const { t } = useTranslation();
  const fileRef = useRef<HTMLInputElement>(null);
  const controlsVisible = usePlayerControlsVisible();

  return (
    <div
      className={cn(
        "sudostream-series-chrome sudostream-series-chrome--upload-only",
        !controlsVisible && "sudostream-series-chrome--idle",
      )}
      aria-hidden={!controlsVisible}
    >
      <input
        ref={fileRef}
        type="file"
        accept=".vtt,.srt,text/vtt,application/x-subrip"
        className="sr-only"
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          if (file) {
            void onUploadSubtitle(file);
          }
        }}
      />
      <button
        type="button"
        className="sudostream-series-chrome__trigger"
        disabled={uploadBusy}
        onClick={() => fileRef.current?.click()}
      >
        {t("player.uploadSubtitle")}
      </button>
    </div>
  );
}
