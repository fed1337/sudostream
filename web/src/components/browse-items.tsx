import { Link } from "react-router";
import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import { LayoutGridIcon, LayoutListIcon } from "lucide-react";

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { Button } from "@/components/ui/button";

export type BrowseLayout = "list" | "grid";

type BrowseLayoutToggleProps = {
  layout: BrowseLayout;
  onLayoutChange: (layout: BrowseLayout) => void;
  /** When true, grid is enabled (film/series catalog). Otherwise stays disabled stub. */
  gridEnabled?: boolean;
};

export function BrowseLayoutToggle({
  layout,
  onLayoutChange,
  gridEnabled = false,
}: BrowseLayoutToggleProps) {
  const { t } = useTranslation();

  return (
    <div className="flex items-center gap-1 rounded-lg border p-1 md:gap-1.5 md:p-1.5">
      <Button
        type="button"
        variant={layout === "list" ? "secondary" : "ghost"}
        size="icon"
        aria-pressed={layout === "list"}
        aria-label={t("browse.layoutList")}
        title={t("browse.layoutList")}
        onClick={() => onLayoutChange("list")}
      >
        <LayoutListIcon />
      </Button>
      <Button
        type="button"
        variant={layout === "grid" ? "secondary" : "ghost"}
        size="icon"
        disabled={!gridEnabled}
        aria-pressed={layout === "grid"}
        aria-label={t("browse.layoutGrid")}
        title={gridEnabled ? t("browse.layoutGrid") : t("browse.layoutGridDisabled")}
        onClick={() => onLayoutChange("grid")}
      >
        <LayoutGridIcon />
      </Button>
    </div>
  );
}

type BrowseBreadcrumbsProps = {
  crumbs: Array<{ name?: string; path?: string }>;
  librarySlug: string;
  roots: string[];
  homeHref: string;
  browseBase: string;
};

function toBrowseSubPath(roots: string[], fullPath: string | undefined): string | undefined {
  if (!fullPath) {
    return undefined;
  }
  if (roots.length <= 1) {
    const libraryRelPath = roots[0] ?? "";
    if (fullPath === libraryRelPath) {
      return undefined;
    }
    const prefix = `${libraryRelPath}/`;
    if (fullPath.startsWith(prefix)) {
      return fullPath.slice(prefix.length);
    }

    return undefined;
  }

  return fullPath;
}

export function BrowseBreadcrumbs({
  crumbs,
  librarySlug,
  roots,
  homeHref,
  browseBase,
}: BrowseBreadcrumbsProps) {
  const { t } = useTranslation();
  const trail = crumbs.filter((crumb) => {
    if (!crumb.path) {
      return false;
    }

    return roots.some(
      (root) => crumb.path === root || (crumb.path?.startsWith(`${root}/`) ?? false),
    );
  });

  return (
    <Breadcrumb>
      <BreadcrumbList>
        <BreadcrumbItem>
          <BreadcrumbLink asChild>
            <Link to={homeHref}>{t("nav.home")}</Link>
          </BreadcrumbLink>
        </BreadcrumbItem>
        <BreadcrumbSeparator />
        <BreadcrumbItem>
          {trail.length === 0 ? (
            <BreadcrumbPage>{librarySlug}</BreadcrumbPage>
          ) : (
            <BreadcrumbLink asChild>
              <Link to={browseBase}>{librarySlug}</Link>
            </BreadcrumbLink>
          )}
        </BreadcrumbItem>
        {trail.map((crumb, index) => {
          const subPath = toBrowseSubPath(roots, crumb.path);
          const isLast = index === trail.length - 1;
          const href = subPath ? `${browseBase}/${subPath}` : browseBase;
          return (
            <Fragment key={crumb.path}>
              <BreadcrumbSeparator />
              <BreadcrumbItem>
                {isLast ? (
                  <BreadcrumbPage>{crumb.name}</BreadcrumbPage>
                ) : (
                  <BreadcrumbLink asChild>
                    <Link to={href}>{crumb.name}</Link>
                  </BreadcrumbLink>
                )}
              </BreadcrumbItem>
            </Fragment>
          );
        })}
      </BreadcrumbList>
    </Breadcrumb>
  );
}
