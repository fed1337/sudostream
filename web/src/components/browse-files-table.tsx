import { useEffect, useMemo, useState } from "react";
import type { ColumnDef, VisibilityState } from "@tanstack/react-table";
import { useTranslation } from "react-i18next";
import { InfoIcon } from "lucide-react";

import type { MediaItem } from "@/api/media";
import { DataTable } from "@/components/ui/data-table";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { formatFileSize } from "@/lib/media-item";
import type { SudoStreamInternalMediafsFolderStats } from "@/client/types.gen";

const columnStorageKey = "sudostream.files.columns";

type BrowseFilesTableProps = {
  items: MediaItem[];
  sort: string;
  order: string;
  dirs: string;
  nameQuery: string;
  stats?: SudoStreamInternalMediafsFolderStats;
  onSort: (sort: string) => void;
  onDirs: (dirs: string) => void;
  onNameQuery: (query: string) => void;
  onOpen: (item: MediaItem) => void;
  onInfo: (item: MediaItem) => void;
};

function loadColumnVisibility(): VisibilityState {
  try {
    const raw = localStorage.getItem(columnStorageKey);
    if (!raw) {
      return {};
    }
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") {
      return {};
    }
    return parsed as VisibilityState;
  } catch {
    return {};
  }
}

function NameFilter({
  nameQuery,
  onNameQuery,
}: {
  nameQuery: string;
  onNameQuery: (query: string) => void;
}) {
  const { t } = useTranslation();
  const [draftQuery, setDraftQuery] = useState(nameQuery);

  return (
    <Input
      value={draftQuery}
      placeholder={t("browse.filterName")}
      aria-label={t("browse.filterName")}
      className="md:max-w-xs"
      onChange={(event) => setDraftQuery(event.target.value)}
      onBlur={() => onNameQuery(draftQuery.trim())}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          onNameQuery(draftQuery.trim());
        }
      }}
    />
  );
}

function formatModified(value: string | undefined): string {
  if (!value) {
    return "—";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  return date.toLocaleString();
}

export function BrowseFilesTable({
  items,
  sort,
  order,
  dirs,
  nameQuery,
  stats,
  onSort,
  onDirs,
  onNameQuery,
  onOpen,
  onInfo,
}: BrowseFilesTableProps) {
  const { t } = useTranslation();
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>(loadColumnVisibility);

  useEffect(() => {
    localStorage.setItem(columnStorageKey, JSON.stringify(columnVisibility));
  }, [columnVisibility]);

  const kindLabel = (kind: string | undefined) => {
    switch (kind) {
      case "folder":
        return t("browse.kindFolder");
      case "video":
        return t("browse.kindVideo");
      case "audio":
        return t("browse.kindAudio");
      case "image":
        return t("browse.kindImage");
      case "subtitle":
        return t("browse.kindSubtitle");
      case "document":
        return t("browse.kindDocument");
      case "archive":
        return t("browse.kindArchive");
      default:
        return kind ? t("browse.kindOther") : "—";
    }
  };

  const sortHeader = (id: string, label: string) => {
    const active = sort === id;
    const mark = active ? (order === "desc" ? " ↓" : " ↑") : "";
    return (
      <button type="button" className="font-medium" onClick={() => onSort(id)}>
        {label}
        {mark}
      </button>
    );
  };

  const columns = useMemo<ColumnDef<MediaItem>[]>(
    () => [
      {
        id: "name",
        accessorKey: "name",
        header: () => sortHeader("name", t("browse.name")),
        cell: ({ row }) => (
          <div className="flex items-center gap-2">
            <button
              type="button"
              className="truncate text-left font-medium hover:underline"
              onClick={() => onOpen(row.original)}
            >
              {row.original.name}
            </button>
            {row.original.isSymlink ? (
              <span className="text-xs text-muted-foreground">{t("browse.symlink")}</span>
            ) : null}
            {!row.original.isDir ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("browse.info")}
                onClick={() => onInfo(row.original)}
              >
                <InfoIcon />
              </Button>
            ) : null}
          </div>
        ),
      },
      {
        id: "extension",
        accessorKey: "extension",
        header: () => sortHeader("ext", t("browse.extension")),
        cell: ({ row }) => row.original.extension || "—",
      },
      {
        id: "kind",
        accessorKey: "kind",
        header: () => sortHeader("kind", t("browse.kind")),
        cell: ({ row }) => kindLabel(row.original.kind),
      },
      {
        id: "size",
        accessorKey: "size",
        header: () => sortHeader("size", t("browse.size")),
        cell: ({ row }) => (row.original.isDir ? "—" : formatFileSize(row.original.size)),
      },
      {
        id: "modified",
        accessorKey: "modifiedAt",
        header: () => sortHeader("modified", t("browse.modified")),
        cell: ({ row }) => formatModified(row.original.modifiedAt),
      },
    ],
    // sortHeader and kindLabel close over the latest sort labels.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [onInfo, onOpen, order, sort, t],
  );

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <NameFilter key={nameQuery} nameQuery={nameQuery} onNameQuery={onNameQuery} />
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant={dirs === "mixed" ? "outline" : "secondary"}
            onClick={() => onDirs(dirs === "mixed" ? "first" : "mixed")}
          >
            {dirs === "mixed" ? t("browse.mixed") : t("browse.foldersFirst")}
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="outline">
                {t("browse.columns")}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {(
                [
                  ["extension", t("browse.extension")],
                  ["kind", t("browse.kind")],
                  ["size", t("browse.size")],
                  ["modified", t("browse.modified")],
                ] as const
              ).map(([id, label]) => (
                <DropdownMenuCheckboxItem
                  key={id}
                  checked={columnVisibility[id] !== false}
                  onCheckedChange={(checked) =>
                    setColumnVisibility((current) => ({ ...current, [id]: checked === true }))
                  }
                >
                  {label}
                </DropdownMenuCheckboxItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      {stats ? (
        <p className="text-sm text-muted-foreground">
          {t("browse.folderStats", {
            folders: stats.folders ?? 0,
            files: stats.files ?? 0,
            bytes: formatFileSize(stats.bytes),
          })}
        </p>
      ) : null}
      <DataTable
        columns={columns}
        data={items}
        getRowId={(row) => row.path ?? row.name ?? ""}
        columnVisibility={columnVisibility}
        onColumnVisibilityChange={setColumnVisibility}
        onRowDoubleClick={onOpen}
      />
    </div>
  );
}
