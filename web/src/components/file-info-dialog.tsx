import { useEffect, useMemo, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { RotateCcwIcon } from "lucide-react";
import { z } from "zod";

import type { MetadataResponse, TrackEdit, VideoFields } from "@/api/metadata";
import type { SudoStreamInternalMetadataMediaStream } from "@/client/types.gen";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { Checkbox } from "@/components/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { useMetadata, usePatchMetadata } from "@/hooks/use-metadata";
import { useRetranslateFormErrors } from "@/hooks/use-retranslate-form-errors";
import { translateApiError } from "@/lib/api-error";
import { formatBitrate, formatDuration, formatFileSize } from "@/lib/media-item";

type FieldKind = "string" | "number" | "list";
type FieldGroup = "details" | "people" | "media";

type DialogField = {
  key: keyof VideoFields;
  labelKey: string;
  kind: FieldKind;
  group: FieldGroup;
  editable?: boolean;
};

const DIALOG_FIELDS: DialogField[] = [
  {
    key: "title",
    labelKey: "metadata.fieldTitle",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "sort_title",
    labelKey: "metadata.fieldSortTitle",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "original_title",
    labelKey: "metadata.fieldOriginalTitle",
    kind: "string",
    group: "details",
    editable: true,
  },
  { key: "show", labelKey: "metadata.fieldShow", kind: "string", group: "details", editable: true },
  {
    key: "season",
    labelKey: "metadata.fieldSeason",
    kind: "number",
    group: "details",
    editable: true,
  },
  {
    key: "episode",
    labelKey: "metadata.fieldEpisode",
    kind: "number",
    group: "details",
    editable: true,
  },
  {
    key: "episode_title",
    labelKey: "metadata.fieldEpisodeTitle",
    kind: "string",
    group: "details",
    editable: true,
  },
  { key: "year", labelKey: "metadata.fieldYear", kind: "number", group: "details", editable: true },
  {
    key: "release_date",
    labelKey: "metadata.fieldReleaseDate",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "description",
    labelKey: "metadata.fieldDescription",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "genres",
    labelKey: "metadata.fieldGenres",
    kind: "list",
    group: "details",
    editable: true,
  },
  {
    key: "content_rating",
    labelKey: "metadata.fieldContentRating",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "language",
    labelKey: "metadata.fieldLanguage",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "country",
    labelKey: "metadata.fieldCountry",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "imdb_id",
    labelKey: "metadata.fieldImdbId",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "tmdb_id",
    labelKey: "metadata.fieldTmdbId",
    kind: "string",
    group: "details",
    editable: true,
  },
  {
    key: "actors",
    labelKey: "metadata.fieldActors",
    kind: "list",
    group: "people",
    editable: true,
  },
  {
    key: "directors",
    labelKey: "metadata.fieldDirectors",
    kind: "list",
    group: "people",
    editable: true,
  },
  {
    key: "writers",
    labelKey: "metadata.fieldWriters",
    kind: "list",
    group: "people",
    editable: true,
  },
  {
    key: "producers",
    labelKey: "metadata.fieldProducers",
    kind: "list",
    group: "people",
    editable: true,
  },
  {
    key: "studio",
    labelKey: "metadata.fieldStudio",
    kind: "string",
    group: "people",
    editable: true,
  },
  {
    key: "composer",
    labelKey: "metadata.fieldComposer",
    kind: "string",
    group: "people",
    editable: true,
  },
  { key: "duration_seconds", labelKey: "metadata.fieldDuration", kind: "string", group: "media" },
  { key: "video_codec", labelKey: "metadata.fieldVideoCodec", kind: "string", group: "media" },
  { key: "audio_codec", labelKey: "metadata.fieldAudioCodec", kind: "string", group: "media" },
  { key: "width", labelKey: "metadata.fieldWidth", kind: "number", group: "media" },
  { key: "height", labelKey: "metadata.fieldHeight", kind: "number", group: "media" },
  { key: "bitrate", labelKey: "metadata.fieldBitrate", kind: "number", group: "media" },
  {
    key: "audio_languages",
    labelKey: "metadata.fieldAudioLanguages",
    kind: "list",
    group: "media",
  },
];

const SOURCE_ALIAS: Record<string, string> = {
  actors: "cast",
  directors: "crew",
  writers: "crew",
  producers: "crew",
  studio: "studios",
  language: "original_language",
};

type DraftValues = Record<string, string>;

function formatDialogValue(value: unknown): string | null {
  if (value === null || value === undefined) {
    return null;
  }
  if (Array.isArray(value)) {
    const parts = value
      .map((item) => {
        if (typeof item === "string" || typeof item === "number") {
          return String(item);
        }
        if (item && typeof item === "object" && "name" in item) {
          const person = item as { name?: string; character?: string; job?: string };
          if (!person.name) {
            return "";
          }
          if (person.character) {
            return `${person.name} (${person.character})`;
          }
          if (person.job) {
            return `${person.name} · ${person.job}`;
          }
          return person.name;
        }
        return "";
      })
      .filter(Boolean);
    return parts.length === 0 ? null : parts.join(", ");
  }
  if (typeof value === "string") {
    const text = value.trim();
    return text === "" ? null : text;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return null;
}

function displayFieldValue(key: string, value: unknown): string | null {
  if (typeof value === "number") {
    if (key === "duration_seconds") {
      return formatDuration(value);
    }
    if (key === "bitrate") {
      return formatBitrate(value);
    }
  }
  return formatDialogValue(value);
}

function fieldToInput(value: unknown, kind: FieldKind): string {
  if (kind === "list" && Array.isArray(value)) {
    return value.filter((item) => typeof item === "string" || typeof item === "number").join(", ");
  }
  if (typeof value === "string" || typeof value === "number") {
    return String(value);
  }
  return "";
}

function sourceFor(metadata: MetadataResponse, key: string): string | undefined {
  return metadata.field_sources?.[key] ?? metadata.field_sources?.[SOURCE_ALIAS[key] ?? ""];
}

function fileValueFor(metadata: MetadataResponse, key: string): string | null {
  const direct = displayFieldValue(key, metadata.file_values?.[key]);
  if (direct) {
    return direct;
  }
  return displayFieldValue(key, metadata.file_values?.[SOURCE_ALIAS[key] ?? ""]);
}

function originLabel(source: string | undefined, t: (key: string) => string): string | null {
  if (!source || source === "container") {
    return null;
  }
  if (source === "user" || source.startsWith("user:")) {
    return t("metadata.originEdited");
  }
  if (source === "filename") {
    return t("metadata.originFilename");
  }
  if (source === "sidecar:nfo" || source === "nfo") {
    return t("metadata.originNfo");
  }
  if (source.startsWith("provider:")) {
    return source.slice("provider:".length).toUpperCase();
  }
  return null;
}

type MetadataDialogProps = {
  open: boolean;
  path?: string;
  name?: string;
  onOpenChange: (open: boolean) => void;
};

export function MetadataDialog({ open, path, name, onOpenChange }: MetadataDialogProps) {
  const { t } = useTranslation();
  const query = useMetadata(path, open && Boolean(path));
  const patch = usePatchMetadata(path ?? "");
  const [editing, setEditing] = useState(false);
  const [showEmpty, setShowEmpty] = useState(false);
  const [target, setTarget] = useState<"library" | "file">("library");
  const [trackDrafts, setTrackDrafts] = useState<TrackDraft[]>([]);
  const [discardOpen, setDiscardOpen] = useState(false);

  const metadata = query.data;
  const fileWritesAllowed = metadata?.file_writes_allowed !== false;
  const defaultTarget = metadata?.default_target === "file" ? "file" : "library";

  useEffect(() => {
    setEditing(false);
    setTarget(defaultTarget);
  }, [path, defaultTarget]);
  const schema = useMemo(() => {
    const shape: Record<string, z.ZodString> = {};
    for (const field of DIALOG_FIELDS) {
      if (field.editable) {
        shape[field.key] = z.string();
      }
    }
    return z.object(shape);
  }, []);

  const form = useForm<DraftValues>({
    resolver: zodResolver(schema),
    defaultValues: {},
  });
  useRetranslateFormErrors(form);

  useEffect(() => {
    const draft: DraftValues = {};
    for (const field of DIALOG_FIELDS) {
      if (field.editable) {
        draft[field.key] = fieldToInput(metadata?.effective?.[field.key], field.kind);
      }
    }
    form.reset(draft);
  }, [metadata, form]);

  const requestClose = (next: boolean) => {
    if (!next && editing && form.formState.isDirty) {
      setDiscardOpen(true);
      return;
    }
    if (!next) {
      setEditing(false);
    }
    onOpenChange(next);
  };

  const discardAndClose = () => {
    setDiscardOpen(false);
    setEditing(false);
    onOpenChange(false);
  };

  const save = form.handleSubmit((values) => {
    const fields: Record<string, string | number | string[] | null> = {};
    for (const field of DIALOG_FIELDS) {
      if (!field.editable) {
        continue;
      }
      const raw = values[field.key]?.trim() ?? "";
      if (raw === "") {
        fields[field.key] = null;
        continue;
      }
      if (field.kind === "number") {
        const parsed = Number(raw);
        fields[field.key] = Number.isFinite(parsed) ? parsed : null;
        continue;
      }
      if (field.kind === "list") {
        fields[field.key] = raw
          .split(/[,;|]/)
          .map((part) => part.trim())
          .filter(Boolean);
        continue;
      }
      fields[field.key] = raw;
    }
    const tracks =
      target === "file" ? changedTracks(metadata?.effective?.streams, trackDrafts) : undefined;
    patch.mutate(
      { target, fields, tracks },
      {
        onSuccess: () => {
          setEditing(false);
          form.reset(values);
        },
      },
    );
  });

  return (
    <>
      <Dialog open={open} onOpenChange={requestClose}>
        <DialogContent className="flex max-h-[min(40rem,calc(100%-2rem))] max-w-2xl flex-col gap-4 overflow-hidden md:text-base">
          <DialogHeader>
            <DialogTitle>{t("browse.metadata")}</DialogTitle>
            <DialogDescription className="break-all">
              {metadata?.display_name || name || path}
            </DialogDescription>
          </DialogHeader>
          <div
            className="min-h-0 flex-1 overflow-y-auto"
            onKeyDown={(event) => {
              if ((event.metaKey || event.ctrlKey) && event.key === "s") {
                event.preventDefault();
                if (editing) {
                  void save();
                }
              }
            }}
          >
            {query.isLoading ? <Skeleton className="h-40 w-full" /> : null}
            {query.isError ? (
              <Alert variant="destructive">
                <AlertTitle>{t("metadata.loadError")}</AlertTitle>
                <AlertDescription>{translateApiError(query.error, t)}</AlertDescription>
              </Alert>
            ) : null}
            {metadata ? (
              <form className="flex flex-col gap-5" onSubmit={save}>
                {patch.isError ? (
                  <Alert variant="destructive">
                    <AlertDescription>{translateApiError(patch.error, t)}</AlertDescription>
                  </Alert>
                ) : null}
                {patch.isSuccess && (patch.data.library_only?.length ?? 0) > 0 ? (
                  <Alert>
                    <AlertDescription>
                      {t("metadata.savedLibraryOnly", {
                        count: patch.data.library_only?.length ?? 0,
                      })}
                    </AlertDescription>
                  </Alert>
                ) : null}
                {(["details", "people", "media"] as const).map((group) => (
                  <section key={group} className="flex flex-col gap-2">
                    <h3 className="text-sm font-medium md:text-base">
                      {t(`metadata.group.${group}`)}
                    </h3>
                    {DIALOG_FIELDS.filter((field) => field.group === group).map((field) => (
                      <DialogRow
                        key={field.key}
                        field={field}
                        metadata={metadata}
                        editing={editing}
                        showEmpty={showEmpty}
                        target={target}
                        register={form.register}
                        onReset={() => {
                          patch.mutate({ target: "library", fields: { [field.key]: null } });
                        }}
                      />
                    ))}
                    {group === "media" && metadata.file_size ? (
                      <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-start gap-2">
                        <span className="text-muted-foreground">{t("metadata.fieldFileSize")}</span>
                        <span>{formatFileSize(metadata.file_size)}</span>
                      </div>
                    ) : null}
                  </section>
                ))}
                {metadata.raw && Object.keys(metadata.raw).length > 0 ? (
                  <Collapsible>
                    <CollapsibleTrigger className="text-sm text-muted-foreground hover:underline md:text-base">
                      {t("metadata.allFileTags")}
                    </CollapsibleTrigger>
                    <CollapsibleContent className="mt-2 flex flex-col gap-1">
                      {Object.entries(metadata.raw).map(([key, value]) => (
                        <p key={key} className="break-all text-sm text-muted-foreground">
                          <span className="font-medium text-foreground">{key}</span> {value}
                        </p>
                      ))}
                    </CollapsibleContent>
                  </Collapsible>
                ) : null}
                <TrackSection
                  editing={editing && target === "file"}
                  streams={metadata.effective?.streams}
                  drafts={trackDrafts}
                  onChange={setTrackDrafts}
                />
                {!editing ? (
                  <label className="flex items-center gap-2 text-sm text-muted-foreground md:text-base">
                    <Checkbox
                      checked={showEmpty}
                      onCheckedChange={(checked) => setShowEmpty(checked === true)}
                    />
                    {t("metadata.showEmpty")}
                  </label>
                ) : null}
              </form>
            ) : null}
          </div>
          <DialogFooter className="flex-row items-center justify-between sm:justify-between">
            {editing && fileWritesAllowed ? (
              <div className="flex items-center gap-2">
                <span className="text-sm text-muted-foreground">{t("metadata.saveTarget")}</span>
                <ButtonGroup>
                  <Button
                    type="button"
                    variant={target === "library" ? "default" : "outline"}
                    onClick={() => setTarget("library")}
                  >
                    {t("metadata.destinationLibrary")}
                  </Button>
                  <Button
                    type="button"
                    variant={target === "file" ? "default" : "outline"}
                    onClick={() => setTarget("file")}
                  >
                    {t("metadata.destinationFile")}
                  </Button>
                </ButtonGroup>
              </div>
            ) : (
              <span />
            )}
            <div className="flex gap-2">
              {editing ? (
                <Button type="button" disabled={patch.isPending} onClick={() => void save()}>
                  {patch.isPending ? <Spinner data-icon="inline-start" /> : null}
                  {t("metadata.save")}
                </Button>
              ) : (
                <Button
                  type="button"
                  onClick={() => {
                    setTrackDrafts(trackDraftsFrom(metadata?.effective?.streams));
                    setEditing(true);
                  }}
                  disabled={!metadata}
                >
                  {t("metadata.edit")}
                </Button>
              )}
              <Button type="button" variant="outline" onClick={() => requestClose(false)}>
                {t("metadata.close")}
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <AlertDialog open={discardOpen} onOpenChange={setDiscardOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("metadata.unsavedTitle")}</AlertDialogTitle>
            <AlertDialogDescription>{t("metadata.unsavedConfirm")}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={discardAndClose}>
              {t("metadata.discard")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

function DialogRow({
  field,
  metadata,
  editing,
  showEmpty,
  target,
  register,
  onReset,
}: {
  field: DialogField;
  metadata: MetadataResponse;
  editing: boolean;
  showEmpty: boolean;
  target: "library" | "file";
  register: ReturnType<typeof useForm<DraftValues>>["register"];
  onReset: () => void;
}) {
  const { t } = useTranslation();
  const rawValue =
    field.key === "actors" && metadata.fields?.cast?.length
      ? metadata.fields.cast
      : metadata.effective?.[field.key];
  const value = displayFieldValue(field.key, rawValue);
  const fileLine = fileValueFor(metadata, field.key);
  const source = sourceFor(metadata, field.key);
  const origin = originLabel(source, t);
  const libraryOnly =
    field.editable &&
    target === "file" &&
    Boolean(metadata.file_writable) &&
    !metadata.file_writable?.[field.key];
  const conflict =
    metadata.identity_conflict && (field.key === "season" || field.key === "episode");
  if (!editing && !showEmpty && !value) {
    return null;
  }

  return (
    <div className="grid grid-cols-[8rem_minmax(0,1fr)] items-start gap-2">
      <span className="text-muted-foreground">{t(field.labelKey)}</span>
      <div className="flex min-w-0 flex-col gap-1">
        {editing && field.editable ? (
          <div className="flex items-center gap-2">
            <Input {...register(field.key)} aria-label={t(field.labelKey)} />
            {source === "user" ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("metadata.resetField")}
                onClick={onReset}
              >
                <RotateCcwIcon />
              </Button>
            ) : null}
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <span className="break-words">{value ?? "—"}</span>
            {origin ? <Badge variant="outline">{origin}</Badge> : null}
            {conflict ? <Badge variant="destructive">{t("metadata.conflict")}</Badge> : null}
            {source === "user" ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("metadata.resetField")}
                onClick={onReset}
              >
                <RotateCcwIcon />
              </Button>
            ) : null}
          </div>
        )}
        {fileLine ? (
          <p className="text-sm text-muted-foreground">
            {t("metadata.fromFile", { value: fileLine })}
          </p>
        ) : null}
        {editing && libraryOnly ? (
          <p className="text-sm text-muted-foreground">{t("metadata.libraryOnlyHint")}</p>
        ) : null}
      </div>
    </div>
  );
}

/** Opens the metadata dialog on the current page via ?meta=. */
export function useOpenMetadata() {
  const [, setSearchParams] = useSearchParams();
  return (path: string) => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.set("meta", path);
        return next;
      },
      { replace: true },
    );
  };
}

/** Page-level dialog bound to the ?meta= query param. */
export function MetadataDialogHost() {
  const [params, setSearchParams] = useSearchParams();
  const path = params.get("meta") ?? "";
  return (
    <MetadataDialog
      open={path !== ""}
      path={path}
      onOpenChange={(open) => {
        if (open) {
          return;
        }
        setSearchParams(
          (prev) => {
            const next = new URLSearchParams(prev);
            next.delete("meta");
            return next;
          },
          { replace: true },
        );
      }}
    />
  );
}

type TrackDraft = {
  index: number;
  type: string;
  title: string;
  language: string;
  defaultOn: boolean;
  forced: boolean;
};

function trackDraftsFrom(
  streams: SudoStreamInternalMetadataMediaStream[] | undefined,
): TrackDraft[] {
  return (streams ?? []).map((stream) => ({
    index: stream.index ?? 0,
    type: stream.type ?? "",
    title: stream.title ?? "",
    language: stream.language ?? "",
    defaultOn: Boolean(stream.default),
    forced: Boolean(stream.forced),
  }));
}

function changedTracks(
  streams: SudoStreamInternalMetadataMediaStream[] | undefined,
  drafts: TrackDraft[],
): TrackEdit[] | undefined {
  const edits: TrackEdit[] = [];
  for (const draft of drafts) {
    const original = (streams ?? []).find((stream) => stream.index === draft.index);
    if (!original) {
      continue;
    }
    const same =
      (original.title ?? "") === draft.title &&
      (original.language ?? "") === draft.language &&
      Boolean(original.default) === draft.defaultOn &&
      Boolean(original.forced) === draft.forced;
    if (same) {
      continue;
    }
    edits.push({
      index: draft.index,
      title: draft.title,
      language: draft.language,
      default: draft.defaultOn,
      forced: draft.forced,
    });
  }

  return edits.length ? edits : undefined;
}

function TrackSection({
  editing,
  streams,
  drafts,
  onChange,
}: {
  editing: boolean;
  streams?: SudoStreamInternalMetadataMediaStream[];
  drafts: TrackDraft[];
  onChange: (drafts: TrackDraft[]) => void;
}) {
  const { t } = useTranslation();
  if (!streams?.length) {
    return null;
  }
  if (!editing) {
    return (
      <div className="flex flex-col gap-1">
        <p className="font-medium">{t("metadata.tracks")}</p>
        {streams.map((stream) => (
          <p key={stream.index} className="text-muted-foreground">
            {[stream.type, stream.language, stream.title].filter(Boolean).join(" · ") || "—"}
          </p>
        ))}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      <p className="font-medium">{t("metadata.tracks")}</p>
      {drafts.map((draft, index) => (
        <div key={draft.index} className="grid gap-2 md:grid-cols-[6rem_1fr_1fr_auto_auto]">
          <span className="self-center text-muted-foreground">{draft.type || draft.index}</span>
          <Input
            value={draft.language}
            aria-label={t("metadata.trackLanguage")}
            placeholder={t("metadata.trackLanguage")}
            onChange={(event) => {
              const next = drafts.slice();
              next[index] = { ...draft, language: event.target.value };
              onChange(next);
            }}
          />
          <Input
            value={draft.title}
            aria-label={t("metadata.trackTitle")}
            placeholder={t("metadata.trackTitle")}
            onChange={(event) => {
              const next = drafts.slice();
              next[index] = { ...draft, title: event.target.value };
              onChange(next);
            }}
          />
          <label className="flex items-center gap-2">
            <Checkbox
              checked={draft.defaultOn}
              onCheckedChange={(checked) => {
                const next = drafts.slice();
                next[index] = { ...draft, defaultOn: checked === true };
                onChange(next);
              }}
            />
            {t("metadata.trackDefault")}
          </label>
          <label className="flex items-center gap-2">
            <Checkbox
              checked={draft.forced}
              onCheckedChange={(checked) => {
                const next = drafts.slice();
                next[index] = { ...draft, forced: checked === true };
                onChange(next);
              }}
            />
            {t("metadata.trackForced")}
          </label>
        </div>
      ))}
    </div>
  );
}
