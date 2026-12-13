import type { FormEvent, ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { useTranslation } from "react-i18next";
import { LogOutIcon, SearchIcon, SettingsIcon, UserIcon } from "lucide-react";

import { AppPreferences } from "@/components/app-preferences";
import { ShortcutsDialog } from "@/components/shortcuts-dialog";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { SidebarTrigger, useSidebar } from "@/components/ui/sidebar";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useIsAdmin, useLogout } from "@/hooks/use-auth";

export function AppTopbar() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const isAdmin = useIsAdmin();
  const logout = useLogout();
  const { isMobile } = useSidebar();

  const submitSearch = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const raw = data.get("q");
    const query = typeof raw === "string" ? raw.trim() : "";
    if (!query) {
      return;
    }
    void navigate(`/search?q=${encodeURIComponent(query)}`);
  };

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b md:h-16 md:gap-3">
      <div className="flex w-full min-w-0 items-center gap-2 px-4 md:gap-3 md:px-5">
        {isMobile ? <SidebarTrigger className="-ml-1 shrink-0" /> : null}

        <form className="min-w-0 flex-1" onSubmit={submitSearch}>
          <Field className="min-w-0 w-full gap-0">
            <FieldLabel htmlFor="header-search" className="sr-only">
              {t("search.title")}
            </FieldLabel>
            <ButtonGroup className="w-full min-w-0">
              <Input
                id="header-search"
                name="q"
                placeholder={t("search.placeholder")}
                autoComplete="off"
                className="min-w-0"
              />
              <Button
                variant="outline"
                size="icon"
                type="submit"
                className="shrink-0"
                aria-label={t("search.title")}
              >
                <SearchIcon />
              </Button>
            </ButtonGroup>
          </Field>
        </form>

        <div className="flex shrink-0 items-center gap-0.5 md:gap-1">
          <AppPreferences />
          <ShortcutsDialog />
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
