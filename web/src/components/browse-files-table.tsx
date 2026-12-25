import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import type { ColumnDef, RowSelectionState, VisibilityState } from "@tanstack/react-table";
import { useTranslation } from "react-i18next";
import { DownloadIcon, PencilIcon, Trash2Icon } from "lucide-react";

import type { MediaItem } from "@/api/media";
import { deleteMediaBulk } from "@/api/playback";
import { DataTable } from "@/components/ui/data-table";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { formatFileSize } from "@/lib/media-item";
import { authenticatedMediaUrl } from "@/lib/media-urls";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { SudoStreamInternalMediafsFolderStats } from "@/client/types.gen";
import { BrowseBulkEdit } from "@/components/browse-bulk-edit";

const columnStorageKey = "sudostream.files.columns";
const typeAheadResetMs = 500;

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
  onOpen: (item: MediaItem, selectedItems: MediaItem[]) => void;
  onInfo: (item: MediaItem) => void;
  onParent?: () => void;
  onChanged?: () => void;
};

function loadColumnVisibility(): VisibilityState {
  try {
    const raw = localStorage.getItem(columnStorageKey);
    if (!raw) {
      return {};
    }
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") {
      return { thumbnail: false };
    }
    const visibility = parsed as VisibilityState;
    if (visibility.thumbnail === undefined) {
      visibility.thumbnail = false;
    }
    return visibility;
  } catch {
    return { thumbnail: false };
  }
}

function LazyThumb({ src, alt }: { src: string; alt: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const node = ref.current;
    if (!node || visible) {
      return;
    }
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        setVisible(true);
        observer.disconnect();
      }
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [visible]);

  return (
    <span ref={ref} className="block h-10 w-16 overflow-hidden rounded-sm bg-muted">
      {visible ? (
        <img src={authenticatedMediaUrl(src)} alt={alt} className="h-full w-full object-cover" />
      ) : null}
    </span>
  );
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

function rowPath(item: MediaItem): string {
  return item.path ?? item.name ?? "";
}

function IconTooltip({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>{children}</TooltipTrigger>
      <TooltipContent sideOffset={6}>{label}</TooltipContent>
    </Tooltip>
  );
}

const rowActionClass = "size-6 md:size-6";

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
  onParent,
  onChanged,
}: BrowseFilesTableProps) {
  const { t } = useTranslation();
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>(loadColumnVisibility);
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
  const [focusIndex, setFocusIndex] = useState(-1);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleteItems, setDeleteItems] = useState<MediaItem[]>([]);
  const [deletePending, setDeletePending] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  const [bulkOpen, setBulkOpen] = useState(false);
  const typeAhead = useRef({ buffer: "", at: 0 });

  useEffect(() => {
    localStorage.setItem(columnStorageKey, JSON.stringify(columnVisibility));
  }, [columnVisibility]);

  const itemKey = items.map((item) => rowPath(item)).join("\n");
  const [selectionKey, setSelectionKey] = useState(itemKey);
  if (selectionKey !== itemKey) {
    setSelectionKey(itemKey);
    setRowSelection({});
    setFocusIndex(-1);
  }

  const selectedItems = items.filter((item) => rowSelection[rowPath(item)]);
  const videoPaths = selectedItems
    .filter((item) => !item.isDir && item.kind === "video" && item.path)
    .map((item) => item.path ?? "");
  const selectedBytes = selectedItems.reduce(
    (sum, item) => sum + (item.isDir ? 0 : (item.size ?? 0)),
    0,
  );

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
        id: "select",
        header: ({ table }) => (
          <Checkbox
            checked={table.getIsAllPageRowsSelected()}
            onCheckedChange={(checked) => table.toggleAllPageRowsSelected(checked === true)}
            aria-label={t("browse.selectPage")}
          />
        ),
        cell: ({ row }) => (
          <Checkbox
            checked={row.getIsSelected()}
            onCheckedChange={(checked) => row.toggleSelected(checked === true)}
            aria-label={t("browse.selectRow")}
            onClick={(event) => event.stopPropagation()}
          />
        ),
      },
      {
        id: "thumbnail",
        header: () => t("browse.thumbnail"),
        cell: ({ row }) => {
          const src = row.original.isDir ? undefined : row.original.actions?.thumbnail;
          if (!src) {
            return "—";
          }
          return <LazyThumb src={src} alt={row.original.name ?? ""} />;
        },
      },
      {
        id: "name",
        accessorKey: "name",
        header: () => sortHeader("name", t("browse.name")),
        cell: ({ row }) => (
          <div className="flex min-w-0 items-center gap-2">
            <button
              type="button"
              className="min-w-0 flex-1 truncate text-left font-medium hover:underline"
              onClick={() => onOpen(row.original, selectedItems)}
            >
              {row.original.name}
            </button>
            {row.original.isSymlink ? (
              <span className="text-xs text-muted-foreground">{t("browse.symlink")}</span>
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
      {
        id: "actions",
        header: () => <span className="sr-only">{t("browse.actions")}</span>,
        cell: ({ row }) => {
          const item = row.original;
          const download = item.isDir ? undefined : item.actions?.download;
          const canDelete = Boolean(item.actions?.canDelete && item.path);
          if (item.isDir && !canDelete) {
            return null;
          }
          return (
            <div className="flex items-center justify-end gap-1.5">
              {download ? (
                <IconTooltip label={t("browse.download")}>
                  <Button variant="ghost" size="icon" className={rowActionClass} asChild>
                    <a
                      href={authenticatedMediaUrl(download)}
                      aria-label={t("browse.download")}
                      onClick={(event) => event.stopPropagation()}
                    >
                      <DownloadIcon />
                    </a>
                  </Button>
                </IconTooltip>
              ) : null}
              {item.isDir ? null : (
                <IconTooltip label={t("browse.edit")}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={rowActionClass}
                    aria-label={t("browse.edit")}
                    onClick={(event) => {
                      event.stopPropagation();
                      onInfo(item);
                    }}
                  >
                    <PencilIcon />
                  </Button>
                </IconTooltip>
              )}
              {canDelete ? (
                <IconTooltip label={t("browse.delete")}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={cn(rowActionClass, "text-destructive hover:text-destructive")}
                    aria-label={t("browse.delete")}
                    onClick={(event) => {
                      event.stopPropagation();
                      setDeleteItems([item]);
                      setDeleteOpen(true);
                    }}
                  >
                    <Trash2Icon />
                  </Button>
                </IconTooltip>
              ) : null}
            </div>
          );
        },
      },
    ],
    // sortHeader and kindLabel close over the latest sort labels.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [onInfo, onOpen, order, selectedItems, sort, t],
  );

  const moveFocus = (delta: number, extend: boolean) => {
    if (items.length === 0) {
      return;
    }
    const next = Math.min(items.length - 1, Math.max(0, focusIndex + delta));
    setFocusIndex(next);
    const path = rowPath(items[next] ?? {});
    if (!path) {
      return;
    }
    setRowSelection((current) => (extend ? { ...current, [path]: true } : { [path]: true }));
  };

  const jumpToPrefix = (key: string) => {
    const now = Date.now();
    const buffer =
      now - typeAhead.current.at < typeAheadResetMs ? typeAhead.current.buffer + key : key;
    typeAhead.current = { buffer, at: now };
    const needle = buffer.toLocaleLowerCase();
    const index = items.findIndex((item) =>
      (item.name ?? "").toLocaleLowerCase().startsWith(needle),
    );
    if (index < 0) {
      return;
    }
    setFocusIndex(index);
    const path = rowPath(items[index] ?? {});
    if (path) {
      setRowSelection({ [path]: true });
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const target = event.target;
    if (
      target instanceof HTMLElement &&
      (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.tagName === "SELECT")
    ) {
      return;
    }
    const focused = items[focusIndex];
    if (event.key === "ArrowDown") {
      event.preventDefault();
      moveFocus(1, event.shiftKey);
      return;
    }
    if (event.altKey && event.key === "ArrowUp") {
      event.preventDefault();
      onParent?.();
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      moveFocus(-1, event.shiftKey);
      return;
    }
    if (event.key === "Enter" && focused) {
      event.preventDefault();
      onOpen(focused, selectedItems);
      return;
    }
    if (event.key === " " && focused && !focused.isDir) {
      event.preventDefault();
      onInfo(focused);
      return;
    }
    if (event.key === "Backspace") {
      event.preventDefault();
      onParent?.();
      return;
    }
    if (event.key === "Delete") {
      event.preventDefault();
      const targets =
        selectedItems.length > 1 ? selectedItems : focused ? [focused] : selectedItems;
      if (targets.length) {
        setDeleteItems(targets);
        setDeleteOpen(true);
      }
      return;
    }
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "a") {
      event.preventDefault();
      const next: RowSelectionState = {};
      for (const item of items) {
        const path = rowPath(item);
        if (path) {
          next[path] = true;
        }
      }
      setRowSelection(next);
      return;
    }
    if (event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) {
      jumpToPrefix(event.key);
    }
  };

  const confirmDelete = async () => {
    const paths = deleteItems.map((item) => rowPath(item)).filter(Boolean);
    if (!paths.length) {
      return;
    }
    setDeletePending(true);
    setDeleteError("");
    try {
      const result = await deleteMediaBulk(paths);
      if (result.failed.length) {
        setDeleteError(t("browse.deletePartial", { count: result.failed.length }));
      }
      setDeleteOpen(false);
      onChanged?.();
    } catch {
      setDeleteError(t("browse.deleteFailed"));
    } finally {
      setDeletePending(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 outline-none" tabIndex={0} onKeyDown={onKeyDown}>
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
                  ["thumbnail", t("browse.thumbnail")],
                  ["extension", t("browse.extension")],
                  ["kind", t("browse.kind")],
                  ["size", t("browse.size")],
                  ["modified", t("browse.modified")],
                ] as const
              ).map(([id, label]) => (
                <DropdownMenuCheckboxItem
                  key={id}
                  checked={
                    id === "thumbnail"
                      ? columnVisibility[id] === true
                      : columnVisibility[id] !== false
                  }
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
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground md:text-base">
          {stats
            ? t("browse.folderStats", {
                folders: stats.folders ?? 0,
                files: stats.files ?? 0,
                bytes: formatFileSize(stats.bytes),
              })
            : null}
          {selectedItems.length
            ? `${stats ? " · " : ""}${t("browse.selected", {
                count: selectedItems.length,
                bytes: formatFileSize(selectedBytes),
              })}`
            : ""}
        </p>
        <div className="flex items-center gap-1.5">
          {videoPaths.length > 1 ? (
            <IconTooltip label={t("browse.bulkEdit")}>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("browse.bulkEdit")}
                onClick={() => setBulkOpen(true)}
              >
                <PencilIcon />
              </Button>
            </IconTooltip>
          ) : null}
          {selectedItems.length > 1 ? (
            <IconTooltip label={t("browse.delete")}>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="text-destructive hover:text-destructive"
                aria-label={t("browse.delete")}
                onClick={() => {
                  setDeleteItems(selectedItems);
                  setDeleteOpen(true);
                }}
              >
                <Trash2Icon />
              </Button>
            </IconTooltip>
          ) : null}
        </div>
      </div>
      {deleteError ? <p className="text-sm text-destructive">{deleteError}</p> : null}
      <BrowseBulkEdit
        open={bulkOpen}
        paths={videoPaths}
        onOpenChange={setBulkOpen}
        onDone={() => onChanged?.()}
      />
      <DataTable
        columns={columns}
        data={items}
        getRowId={(row) => rowPath(row)}
        columnVisibility={columnVisibility}
        onColumnVisibilityChange={setColumnVisibility}
        rowSelection={rowSelection}
        onRowSelectionChange={setRowSelection}
        focusedRowId={focusIndex >= 0 ? rowPath(items[focusIndex] ?? {}) : undefined}
        onRowClick={(item) => {
          const index = items.findIndex((row) => rowPath(row) === rowPath(item));
          setFocusIndex(index);
        }}
        onRowDoubleClick={(item) => onOpen(item, selectedItems)}
      />
      <AlertDialog
        open={deleteOpen}
        onOpenChange={(open) => {
          setDeleteOpen(open);
          if (!open) {
            setDeleteItems([]);
          }
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("browse.deleteTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("browse.deleteDescription", { count: deleteItems.length })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deletePending}>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction disabled={deletePending} onClick={() => void confirmDelete()}>
              {t("browse.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
