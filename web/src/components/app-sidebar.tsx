import { useLocation } from "react-router";
import { useTranslation } from "react-i18next";
import { PanelLeftIcon } from "lucide-react";

import { NavAdmin } from "@/components/nav-admin";
import { NavMain } from "@/components/nav-main";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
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
