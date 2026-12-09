import type { FormEvent, ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { useTranslation } from "react-i18next";
import { LogOutIcon, SearchIcon, SettingsIcon, SquarePlayIcon, UserIcon } from "lucide-react";

import { AppPreferences } from "@/components/app-preferences";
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
      <div className="flex w-full items-center gap-2 px-4 md:gap-3 md:px-5">
        {isMobile ? <SidebarTrigger className="-ml-1" /> : null}
        <Link
          to="/"
          className="flex shrink-0 items-center gap-2 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring"
          aria-label={t("app.name")}
        >
          <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground md:size-9">
            <SquarePlayIcon className="size-4 md:size-5" />
          </div>
          <span className="hidden font-medium sm:inline">{t("app.name")}</span>
        </Link>

        <form className="mx-auto min-w-0 flex-1 max-w-2xl" onSubmit={submitSearch}>
          <Field>
            <FieldLabel htmlFor="header-search" className="sr-only">
              {t("search.title")}
            </FieldLabel>
            <ButtonGroup className="w-full">
              <Input
                id="header-search"
                name="q"
                placeholder={t("search.placeholder")}
                autoComplete="off"
              />
              <Button variant="outline" size="icon" type="submit" aria-label={t("search.title")}>
                <SearchIcon />
              </Button>
            </ButtonGroup>
          </Field>
        </form>

        <div className="ml-auto flex shrink-0 items-center gap-0.5 md:gap-1">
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
