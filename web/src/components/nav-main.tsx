import { useTranslation } from "react-i18next";
import { HomeIcon, LibraryIcon } from "lucide-react";

import { SidebarNavItem, type SidebarNavItemConfig } from "@/components/sidebar-nav-item";
import { SidebarGroup, SidebarGroupLabel, SidebarMenu } from "@/components/ui/sidebar";

export function NavMain() {
  const { t } = useTranslation();

  const videoItems: SidebarNavItemConfig[] = [
    { title: t("nav.home"), url: "/video", icon: HomeIcon, end: true },
    { title: t("nav.libraries"), url: "/video/libraries", icon: LibraryIcon, end: false },
  ];
  const musicItems: SidebarNavItemConfig[] = [
    { title: t("nav.home"), url: "/audio", icon: HomeIcon, end: true },
    { title: t("nav.libraries"), url: "/audio/libraries", icon: LibraryIcon, end: false },
  ];

  return (
    <>
      <SidebarGroup>
        <SidebarGroupLabel>{t("nav.videoMenu")}</SidebarGroupLabel>
        <SidebarMenu>
          {videoItems.map((item) => (
            <SidebarNavItem key={item.url} item={item} />
          ))}
        </SidebarMenu>
      </SidebarGroup>
      <SidebarGroup>
        <SidebarGroupLabel>{t("nav.musicMenu")}</SidebarGroupLabel>
        <SidebarMenu>
          {musicItems.map((item) => (
            <SidebarNavItem key={item.url} item={item} />
          ))}
        </SidebarMenu>
      </SidebarGroup>
    </>
  );
}
