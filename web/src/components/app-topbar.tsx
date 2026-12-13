import type { ReactNode } from "react";
import { Link } from "react-router";
import { useTranslation } from "react-i18next";
import { LogOutIcon, SettingsIcon, UserIcon } from "lucide-react";

import { AppPreferences } from "@/components/app-preferences";
import { SearchPalette } from "@/components/search-palette";
import { Button } from "@/components/ui/button";
import { SidebarTrigger, useSidebar } from "@/components/ui/sidebar";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useIsAdmin, useLogout } from "@/hooks/use-auth";

export function AppTopbar() {
  const { t } = useTranslation();
  const isAdmin = useIsAdmin();
  const logout = useLogout();
  const { isMobile } = useSidebar();

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b md:h-16 md:gap-3">
      <div className="flex w-full min-w-0 items-center gap-2 px-4 md:gap-3 md:px-5">
        {isMobile ? <SidebarTrigger className="-ml-1 shrink-0" /> : null}

        <div className="min-w-0 flex-1">
          <SearchPalette />
        </div>

        <div className="flex shrink-0 items-center gap-0.5 md:gap-1">
          <AppPreferences />
          <TopbarIconLink to="/user" label={t("nav.user")}>
            <UserIcon />
          </TopbarIconLink>
          {isAdmin ? (
            <TopbarIconLink to="/admin/libraries" label={t("nav.admin")}>
              <SettingsIcon />
            </TopbarIconLink>
          ) : null}
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("nav.logout")}
                onClick={() => {
                  void logout();
                }}
              >
                <LogOutIcon />
              </Button>
            </TooltipTrigger>
            <TooltipContent sideOffset={6}>{t("nav.logout")}</TooltipContent>
          </Tooltip>
        </div>
      </div>
    </header>
  );
}

function TopbarIconLink({
  to,
  label,
  children,
}: {
  to: string;
  label: string;
  children: ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="icon" asChild>
          <Link to={to} aria-label={label}>
            {children}
          </Link>
        </Button>
      </TooltipTrigger>
      <TooltipContent sideOffset={6}>{label}</TooltipContent>
    </Tooltip>
  );
}
