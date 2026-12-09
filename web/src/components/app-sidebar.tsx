import { Link, useLocation } from "react-router";
import { useTranslation } from "react-i18next";
import { PanelLeftIcon, SquarePlayIcon } from "lucide-react";

import { NavAdmin } from "@/components/nav-admin";
import { NavMain } from "@/components/nav-main";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  useSidebar,
} from "@/components/ui/sidebar";

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const { t } = useTranslation();
  const location = useLocation();
  const { toggleSidebar, state, isMobile } = useSidebar();
  const inAdmin = location.pathname.startsWith("/admin");

  return (
    <Sidebar collapsible="icon" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton asChild tooltip={t("app.name")} size="lg">
              <Link to="/">
                <div className="flex aspect-square size-8 shrink-0 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground md:size-10">
                  <SquarePlayIcon className="size-5 md:size-6" />
                </div>
                <div className="grid min-w-0 flex-1 text-left text-sm leading-tight group-data-[collapsible=icon]:hidden md:text-base">
                  <span className="truncate font-medium">{t("app.name")}</span>
                  <span className="truncate text-xs text-muted-foreground md:text-sm">
                    {t("app.tagline")}
                  </span>
                </div>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>{inAdmin ? <NavAdmin /> : <NavMain />}</SidebarContent>
      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              type="button"
              tooltip={t("nav.toggleSidebar")}
              onClick={toggleSidebar}
            >
              <PanelLeftIcon />
              <span>
                {state === "collapsed" && !isMobile
                  ? t("nav.expandSidebar")
                  : t("nav.collapseSidebar")}
              </span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  );
}
