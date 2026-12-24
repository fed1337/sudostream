import "@videojs/react/audio/skin.css";

import { Audio, AudioPlayer, AudioSkin } from "@videojs/react/audio";

type AudioJSPlayerProps = {
  src: string;
  onError: () => void;
};

export function AudioJSPlayer({ src, onError }: AudioJSPlayerProps) {
  return (
    <AudioPlayer>
      <AudioSkin className="w-full">
        <Audio src={src} autoPlay onError={onError} />
      </AudioSkin>
    </AudioPlayer>
  );
}
