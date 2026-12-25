import { useEffect, useRef, useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useLocation, useNavigate, useParams, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { FolderOpenIcon, HardDriveIcon } from "lucide-react";

import {
  fetchBrowse,
  fetchLibraries,
  libraryBrowsePath,
  libraryRoots,
  type MediaItem,
} from "@/api/media";
import { BrowseFilesTable } from "@/components/browse-files-table";
import {
  BrowseBreadcrumbs,
  BrowseLayoutToggle,
  type BrowseLayout,
} from "@/components/browse-items";
import { ListPager } from "@/components/list-pager";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { useAudioPlayer } from "@/components/player/audio-player-context";
import { buildAudioQueue } from "@/lib/audio-queue";
import { isPlayableVideo } from "@/lib/media-item";
import { authenticatedMediaUrl, isAudioFilename, playerPath } from "@/lib/media-urls";
import { getLibraryViewMode, setLibraryViewMode } from "@/lib/library-view";
import {
  libraryBrowseHref,
  libraryCatalogPath,
  sectionForLibraryType,
  sectionHomePath,
  sectionLibrariesPath,
  type MediaSection,
} from "@/lib/media-section";
import { FILES_PAGE_SIZE, pageToOffset, parsePageParam } from "@/lib/pagination";
import { cn } from "@/lib/utils";
import { ApiErrorMessage, isApiErrorMessage, translateApiError } from "@/lib/api-error";

function folderHref(
  section: MediaSection,
  slug: string,
  roots: string[],
  itemPath: string | undefined,
): string {
  if (!itemPath) {
    return libraryBrowseHref(section, slug);
  }

  if (roots.length <= 1) {
    const libraryRelPath = roots[0] ?? "";
    const prefix = `${libraryRelPath}/`;
    const subPath = itemPath.startsWith(prefix)
      ? itemPath.slice(prefix.length)
      : itemPath === libraryRelPath
        ? ""
        : itemPath;

    return libraryBrowseHref(section, slug, subPath || undefined);
  }

  return libraryBrowseHref(section, slug, itemPath);
}

function libraryRelativeCrumbs(
  roots: string[],
  breadcrumbs: Array<{ name?: string; path?: string }>,
) {
  return breadcrumbs.filter((crumb) => {
    if (!crumb.path) {
      return false;
    }

    return roots.some(
      (root) => crumb.path === root || (crumb.path?.startsWith(`${root}/`) ?? false),
    );
  });
}

function MediaEmptyState({ title, description }: { title: string; description: string }) {
  return (
    <Empty className="border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <HardDriveIcon />
        </EmptyMedia>
        <EmptyTitle>{title}</EmptyTitle>
        <EmptyDescription>{description}</EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}

function BrowsePageShell({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn("flex flex-col gap-4", className)}>{children}</div>;
}

function BrowsePageHeader({
  libraryName,
  crumbs,
  librarySlug,
  roots,
  layout,
  onLayoutChange,
  gridEnabled,
  homeHref,
  browseBase,
}: {
  libraryName: string;
  crumbs: Array<{ name?: string; path?: string }>;
  librarySlug: string;
  roots: string[];
  layout: BrowseLayout;
  onLayoutChange: (layout: BrowseLayout) => void;
  gridEnabled: boolean;
  homeHref: string;
  browseBase: string;
}) {
  return (
    <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-3xl font-semibold tracking-tight">{libraryName}</h1>
        <BrowseBreadcrumbs
          crumbs={crumbs}
          librarySlug={librarySlug}
          roots={roots}
          homeHref={homeHref}
          browseBase={browseBase}
        />
      </div>
      <BrowseLayoutToggle
        layout={layout}
        onLayoutChange={onLayoutChange}
        gridEnabled={gridEnabled}
      />
    </div>
  );
}

export default function LibraryBrowsePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const audioPlayer = useAudioPlayer();
  const location = useLocation();
  const queryClient = useQueryClient();
  const returnTo = `${location.pathname}${location.search}`;
  const { slug, "*": splatPath } = useParams<{ slug: string; "*": string | undefined }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const page = parsePageParam(searchParams.get("page"));
  const sort = searchParams.get("sort") ?? "name";
  const order = searchParams.get("order") ?? "asc";
  const dirs = searchParams.get("dirs") ?? "first";
  const nameQuery = searchParams.get("q") ?? "";
  const kinds = searchParams.getAll("kind");
  const [layout, setLayout] = useState<BrowseLayout>("list");
  const isLibraryRoot = !splatPath;

  const librariesQuery = useQuery({
    queryKey: ["libraries"],
    queryFn: fetchLibraries,
  });

  const library = librariesQuery.data?.find((entry) => entry.slug === slug);
  const catalogCapable = library?.type === "film" || library?.type === "series";
  const section = sectionForLibraryType(library?.type);
  const browseBase = slug ? libraryBrowseHref(section, slug) : sectionLibrariesPath(section);
  const roots = library ? libraryRoots(library) : [];
  const isVirtualRoot = roots.length > 1 && isLibraryRoot;

  useEffect(() => {
    if (catalogCapable && slug && isLibraryRoot && getLibraryViewMode(slug) === "catalog") {
      void navigate(libraryCatalogPath(slug), { replace: true });
    }
  }, [catalogCapable, slug, isLibraryRoot, navigate]);

  const prevSplatPath = useRef(splatPath);
  useEffect(() => {
    if (prevSplatPath.current === splatPath) {
      return;
    }
    prevSplatPath.current = splatPath;
    setSearchParams(
      (prev) => {
        if (!prev.has("page")) {
          return prev;
        }
        const next = new URLSearchParams(prev);
        next.delete("page");
        return next;
      },
      { replace: true },
    );
  }, [splatPath, setSearchParams]);

  const browseQuery = useQuery({
    queryKey: [
      "browse",
      library?.id,
      splatPath,
      page,
      sort,
      order,
      dirs,
      nameQuery,
      kinds.join(","),
    ],
    queryFn: () =>
      fetchBrowse(libraryBrowsePath(library!, splatPath), {
        limit: FILES_PAGE_SIZE,
        offset: pageToOffset(page, FILES_PAGE_SIZE),
        sort,
        order,
        dirs,
        q: nameQuery,
        kind: kinds,
      }),
    enabled: Boolean(library) && !isVirtualRoot,
  });
  const browsingFile =
    browseQuery.isError &&
    isApiErrorMessage(browseQuery.error, ApiErrorMessage.pathIsNotADirectory);

  useEffect(() => {
    if (!browsingFile || !slug || !splatPath) {
      return;
    }

    const parent = splatPath.split("/").filter(Boolean).slice(0, -1).join("/");
    void navigate(libraryBrowseHref(section, slug, parent || undefined), {
      replace: true,
    });
  }, [browsingFile, navigate, section, slug, splatPath]);

  const replaceBrowseParams = (mutate: (params: URLSearchParams) => void) => {
    setSearchParams(
      (prev) => {
        const params = new URLSearchParams(prev);
        mutate(params);
        params.delete("page");
        return params;
      },
      { replace: true },
    );
  };

  const setPage = (next: number) => {
    setSearchParams(
      (prev) => {
        const params = new URLSearchParams(prev);
        if (next <= 1) {
          params.delete("page");
        } else {
          params.set("page", String(next));
        }
        return params;
      },
      { replace: true },
    );
  };

  const handleLayoutChange = (next: BrowseLayout) => {
    if (next === "grid" && catalogCapable && slug) {
      setLibraryViewMode(slug, "catalog");
      void navigate(libraryCatalogPath(slug));
      return;
    }

    if (next === "list" && catalogCapable && slug) {
      setLibraryViewMode(slug, "files");
    }

    setLayout(next);
  };

  if (librariesQuery.isLoading) {
    return (
      <BrowsePageShell>
        <Skeleton className="h-10 w-64" />
        <Skeleton className="h-5 w-80" />
        <Skeleton className="h-64 w-full rounded-xl" />
      </BrowsePageShell>
    );
  }

  if (librariesQuery.isError) {
    return (
      <BrowsePageShell>
        <Alert variant="destructive">
          <AlertTitle>{t("library.loadError")}</AlertTitle>
          <AlertDescription>{t("common.error")}</AlertDescription>
        </Alert>
      </BrowsePageShell>
    );
  }

  if (!library) {
    return (
      <BrowsePageShell>
        <MediaEmptyState
          title={t("library.libraryNotFoundTitle")}
          description={t("library.libraryNotFoundDescription")}
        />
      </BrowsePageShell>
    );
  }

  if (!isVirtualRoot && (browseQuery.isLoading || browsingFile)) {
    return (
      <BrowsePageShell>
        <Skeleton className="h-10 w-64" />
        <Skeleton className="h-5 w-80" />
        <Skeleton className="h-64 w-full rounded-xl" />
      </BrowsePageShell>
    );
  }

  if (!isVirtualRoot && (browseQuery.isError || !browseQuery.data)) {
    if (isLibraryRoot) {
      return (
        <BrowsePageShell>
          <MediaEmptyState
            title={t("library.mediaEmptyTitle")}
            description={t("library.mediaEmptyDescription")}
          />
        </BrowsePageShell>
      );
    }

    return (
      <BrowsePageShell>
        <Alert variant="destructive">
          <AlertTitle>{t("library.loadError")}</AlertTitle>
          <AlertDescription>
            {translateApiError(browseQuery.error, t, { fallbackKey: "common.error" })}
          </AlertDescription>
        </Alert>
      </BrowsePageShell>
    );
  }

  const librarySlug = library.slug ?? slug ?? "";
  const virtualItems: MediaItem[] = isVirtualRoot
    ? roots.map((root) => ({
        name: root.split("/").pop() ?? root,
        path: root,
        isDir: true,
        kind: "folder",
        baseName: root.split("/").pop() ?? root,
        mimeType: "inode/directory",
      }))
    : [];
  const children = isVirtualRoot ? virtualItems : (browseQuery.data?.folder?.children ?? []);
  const total = isVirtualRoot ? virtualItems.length : (browseQuery.data?.total ?? children.length);
  const crumbs = isVirtualRoot
    ? []
    : libraryRelativeCrumbs(roots, browseQuery.data?.breadcrumbs ?? []);
  const openFolder = (item: MediaItem) => {
    void navigate(folderHref(section, librarySlug, roots, item.path));
  };

  if (total === 0) {
    return (
      <BrowsePageShell>
        <BrowsePageHeader
          libraryName={library.name ?? librarySlug}
          crumbs={crumbs}
          librarySlug={librarySlug}
          roots={roots}
          layout={layout}
          onLayoutChange={handleLayoutChange}
          gridEnabled={catalogCapable}
          homeHref={sectionHomePath(section)}
          browseBase={browseBase}
        />
        {isLibraryRoot ? (
          <MediaEmptyState
            title={t("library.mediaEmptyTitle")}
            description={t("library.mediaEmptyDescription")}
          />
        ) : (
          <Empty className="border">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <FolderOpenIcon />
              </EmptyMedia>
              <EmptyTitle>{t("library.emptyFolder")}</EmptyTitle>
              <EmptyDescription>{t("library.emptyFolderDescription")}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
      </BrowsePageShell>
    );
  }

  return (
    <BrowsePageShell>
      <BrowsePageHeader
        libraryName={library.name ?? librarySlug}
        crumbs={crumbs}
        librarySlug={librarySlug}
        roots={roots}
        layout={layout}
        onLayoutChange={handleLayoutChange}
        gridEnabled={catalogCapable}
        homeHref={sectionHomePath(section)}
        browseBase={browseBase}
      />

      <section className="flex flex-col gap-3">
        {layout === "list" ? (
          <BrowseFilesTable
            items={children}
            sort={sort}
            order={order}
            dirs={dirs}
            nameQuery={nameQuery}
            stats={isVirtualRoot ? undefined : browseQuery.data?.folderStats}
            onSort={(next) =>
              replaceBrowseParams((params) => {
                if (params.get("sort") === next) {
                  params.set("order", order === "asc" ? "desc" : "asc");
                } else {
                  params.set("sort", next);
                  params.set("order", next === "size" || next === "modified" ? "desc" : "asc");
                }
              })
            }
            onDirs={(next) =>
              replaceBrowseParams((params) => {
                if (next === "first") {
                  params.delete("dirs");
                } else {
                  params.set("dirs", next);
                }
              })
            }
            onNameQuery={(next) =>
              replaceBrowseParams((params) => {
                if (next) {
                  params.set("q", next);
                } else {
                  params.delete("q");
                }
              })
            }
            onOpen={(item, selectedItems) => {
              if (item.isDir || item.kind === "folder") {
                openFolder(item);
                return;
              }
              if (!item.path) {
                return;
              }
              if (isPlayableVideo(item) || item.kind === "video") {
                void navigate(
                  playerPath(item.path, returnTo, {
                    mimeType: item.mimeType,
                    name: item.name,
                  }),
                );
                return;
              }
              if (item.kind === "audio" || isAudioFilename(item.name ?? item.path)) {
                audioPlayer.playQueue(buildAudioQueue(item, children, selectedItems), item.path);
                return;
              }
              if (item.actions?.download) {
                window.location.assign(authenticatedMediaUrl(item.actions.download));
              }
            }}
            onInfo={(item) =>
              setSearchParams(
                (prev) => {
                  const next = new URLSearchParams(prev);
                  if (item.path) {
                    next.set("meta", item.path);
                  }
                  return next;
                },
                { replace: true },
              )
            }
            onParent={() => {
              if (!crumbs.length) {
                void navigate(sectionLibrariesPath(section));
                return;
              }
              if (crumbs.length === 1) {
                void navigate(libraryBrowseHref(section, librarySlug));
                return;
              }
              void navigate(
                folderHref(section, librarySlug, roots, crumbs[crumbs.length - 2]?.path),
              );
            }}
            onChanged={() => {
              void queryClient.invalidateQueries({ queryKey: ["browse"] });
            }}
          />
        ) : (
          <p className="text-muted-foreground">{t("browse.layoutGridDisabled")}</p>
        )}
        <ListPager page={page} total={total} pageSize={FILES_PAGE_SIZE} onPageChange={setPage} />
      </section>
    </BrowsePageShell>
  );
}
