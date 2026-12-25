import { Outlet } from "react-router";

import { AppFooter } from "@/components/app-footer";
import { AppSidebar } from "@/components/app-sidebar";
import { AppTopbar } from "@/components/app-topbar";
import { MetadataDialogHost } from "@/components/file-info-dialog";
import { AudioPlayerBar } from "@/components/player/audio-player-bar";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";

export function DashboardLayout() {
  return (
    <SidebarProvider storageId="main">
      <AppSidebar />
      <SidebarInset className="min-h-svh text-base">
        <AppTopbar />
        <div className="flex flex-1 flex-col gap-4 p-4 pt-2 md:gap-6 md:p-6">
          <Outlet />
        </div>
        <AudioPlayerBar />
        <AppFooter />
        <MetadataDialogHost />
      </SidebarInset>
    </SidebarProvider>
  );
}
