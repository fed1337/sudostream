import { useCallback, useState } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowLeftIcon, DownloadIcon } from "lucide-react";

import { fetchPlayback } from "@/api/playback";
import { AppPreferences } from "@/components/app-preferences";
import { AudioJSPlayer } from "@/components/player/audiojs-player";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { buildDeviceProfile } from "@/lib/device-profile";
import { absoluteApiUrl, authenticatedMediaUrl, mediaActionsForPath } from "@/lib/media-urls";

export default function AudioPlayerPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { "*": mediaPath } = useParams<{ "*": string | undefined }>();
  const returnTo = searchParams.get("return") ?? "/";
  const [playerError, setPlayerError] = useState(false);
  const handlePlayerError = useCallback(() => setPlayerError(true), []);

  const playbackQuery = useQuery({
    queryKey: ["playback", mediaPath, "audio"],
    queryFn: () =>
      fetchPlayback(mediaPath!, {
        transcode: false,
        deviceProfile: buildDeviceProfile(),
      }),
    enabled: Boolean(mediaPath),
  });

  if (!mediaPath) {
    return (
      <div className="flex min-h-svh items-center justify-center p-4">
        <Alert variant="destructive" className="max-w-lg">
          <AlertTitle>{t("player.loadError")}</AlertTitle>
          <AlertDescription>{t("player.notFound")}</AlertDescription>
        </Alert>
      </div>
    );
  }

  const fileName = mediaPath.split("/").pop() ?? mediaPath;
  const title = searchParams.get("title") ?? fileName;
  const media = mediaActionsForPath(mediaPath, { name: fileName });
  const downloadUrl = authenticatedMediaUrl(media.download);
  const playback = playbackQuery.data;
  const streamUrl =
    playback?.playMethod === "directPlay" && playback.streamUrl
      ? absoluteApiUrl(playback.streamUrl)
      : null;
  const playbackError =
    playbackQuery.isError ||
    playerError ||
    playback?.status === "error" ||
    (!playbackQuery.isLoading && !streamUrl);

  return (
    <div className="flex h-svh min-h-0 flex-col overflow-hidden">
      <header className="flex h-14 shrink-0 items-center gap-2 border-b md:h-16 md:gap-3">
        <div className="flex min-w-0 flex-1 items-center gap-2 px-4 md:gap-3 md:px-5">
          <Button variant="ghost" onClick={() => void navigate(returnTo)}>
            <ArrowLeftIcon data-icon="inline-start" />
            {t("player.back")}
          </Button>
          <h1 className="min-w-0 truncate text-base font-semibold md:text-lg">{title}</h1>
          <div className="ml-auto flex shrink-0 items-center gap-1 md:gap-2">
            <Button asChild variant="outline">
              <a href={downloadUrl} download={media.name}>
                <DownloadIcon data-icon="inline-start" />
                {t("player.download")}
              </a>
            </Button>
            <AppPreferences />
          </div>
        </div>
      </header>
      <div className="flex min-h-0 flex-1 items-center justify-center bg-background p-6">
        {playbackQuery.isLoading ? <Skeleton className="h-24 w-full max-w-3xl rounded-xl" /> : null}
        {playbackError ? (
          <Alert variant="destructive" className="max-w-lg">
            <AlertTitle>{t("player.loadError")}</AlertTitle>
            <AlertDescription>{playback?.error ?? t("player.transcodeError")}</AlertDescription>
          </Alert>
        ) : null}
        {streamUrl && !playbackError ? (
          <div className="w-full max-w-3xl">
            <AudioJSPlayer src={streamUrl} onError={handlePlayerError} />
          </div>
        ) : null}
      </div>
    </div>
  );
}
