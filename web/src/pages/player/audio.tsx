import { useEffect } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";

import { useAudioPlayer } from "@/components/player/audio-player-context";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";

export default function AudioPlayerPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { "*": mediaPath } = useParams<{ "*": string | undefined }>();
  const returnTo = searchParams.get("return") ?? "/audio/libraries";
  const { playPath } = useAudioPlayer();
  const title = searchParams.get("title") ?? undefined;

  useEffect(() => {
    if (!mediaPath) {
      return;
    }
    playPath(mediaPath, title);
    void navigate(returnTo, { replace: true });
  }, [mediaPath, navigate, playPath, returnTo, title]);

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

  return null;
}
