import { Outlet } from "react-router";

import { AudioPlayerProvider } from "@/components/player/audio-player-provider";

export function AuthenticatedLayout() {
  return (
    <AudioPlayerProvider>
      <Outlet />
    </AudioPlayerProvider>
  );
}
