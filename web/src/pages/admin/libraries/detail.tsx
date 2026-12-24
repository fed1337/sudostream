import { useMemo, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useForm, type Resolver } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { ArrowLeftIcon, FolderPlusIcon, Trash2Icon } from "lucide-react";
import { z } from "zod";

import type {
  InternalHttpapiProviderAvailability,
  SudoStreamInternalMaintenanceScheduleInput,
} from "@/client/types.gen";
import {
  getApiAdminFolderTreeQueryKey,
  getApiAdminLibrariesByIdMaintenanceOptions,
  getApiAdminLibrariesByIdProvidersOptions,
  getApiAdminLibrariesOptions,
  getApiAdminMaintenanceRunsQueryKey,
} from "@/client/@tanstack/react-query.gen";
import {
  deleteApiAdminLibrariesById,
  deleteApiAdminLibrariesByIdRoots,
  patchApiAdminLibrariesById,
  patchApiAdminLibrariesByIdMaintenance,
  patchApiAdminLibrariesByIdProviders,
  postApiAdminLibrariesByIdRoots,
  postApiAdminMaintenanceByActionRun,
  postApiAdminMaintenanceRunsByIdCancel,
} from "@/client/sdk.gen";
import { libraryRoots } from "@/api/media";
import { ConfirmActionButton } from "@/components/confirm-action-button";
import { FieldHelp } from "@/components/field-help";
import { FolderTreePicker } from "@/components/folder-tree-picker";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { useRetranslateFormErrors } from "@/hooks/use-retranslate-form-errors";
import { extractApiErrorMessage, translateApiError } from "@/lib/api-error";
import { isLibraryType, LIBRARY_TYPES, libraryTypeLabelKey } from "@/lib/library-types";
import {
  LIBRARY_CARD_TITLE_CLASS,
  LibraryFileWritesCard,
  MaintenanceActionCard,
  ProviderTaskCard,
  type ProviderTaskValues,
} from "@/pages/admin/libraries/maintenance-cards";

type ScheduleInput = SudoStreamInternalMaintenanceScheduleInput;
type ProviderAvailability = InternalHttpapiProviderAvailability;

const METADATA_ACTION = "metadata.scan";
const METADATA_REMAP_ACTION = "metadata.remap";
const THUMBS_ACTION = "thumbnails.warm";
const PROVIDERS_METADATA_ACTION = "providers.metadata";
const PROVIDERS_POSTERS_ACTION = "providers.posters";
const PROVIDERS_SUBTITLES_ACTION = "providers.subtitles";
const SKIP_INTRO_ACTION = "playback.skip.detect";
const NONE_PROVIDER = "none";
const DEFAULT_REMUX_ASYNC_MB = 2048;

type ProvidersSaveBody = {
  metadataProvider: string;
  posterProvider: string;
  subtitleProvider: string;
  subtitleLanguages: string[];
  allowOverrideUserMetadata: boolean;
  metadataApplyMode: string;
  metadataWriteTarget: string;
  dialogWriteTarget: string;
  allowFileWrites: boolean;
  remuxAsyncMb: number;
};
export { MaintenanceActionCard } from "@/pages/admin/libraries/maintenance-cards";

export default function AdminLibraryDetailPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { id = "" } = useParams();
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pickerSelected, setPickerSelected] = useState<string[]>([]);

  const [providersMetadataValidationError, setProvidersMetadataValidationError] = useState<
    string | null
  >(null);
  const [providersPostersValidationError, setProvidersPostersValidationError] = useState<
    string | null
  >(null);
  const [providersSubtitlesValidationError, setProvidersSubtitlesValidationError] = useState<
    string | null
  >(null);

  const librariesQuery = useQuery({
    ...getApiAdminLibrariesOptions(),
  });
  const maintenanceQuery = useQuery({
    ...getApiAdminLibrariesByIdMaintenanceOptions({ path: { id } }),
    enabled: Boolean(id),
    refetchInterval: (query) => {
      const actions = query.state.data?.actions ?? [];
      return actions.some((action) => action.running) ? 10_000 : false;
    },
  });

  const library = (librariesQuery.data?.libraries ?? []).find((item) => item.id === id);
  const supportsProviders = library?.type === "film" || library?.type === "series";

  const providersQuery = useQuery({
    ...getApiAdminLibrariesByIdProvidersOptions({ path: { id } }),
    enabled: Boolean(id) && supportsProviders,
  });

  const [metadataCron, setMetadataCron] = useState("");
  const [metadataEnabled, setMetadataEnabled] = useState(false);
  const [remapCron, setRemapCron] = useState("");
  const [remapEnabled, setRemapEnabled] = useState(false);
  const [thumbsCron, setThumbsCron] = useState("");
  const [thumbsEnabled, setThumbsEnabled] = useState(false);
  const [providersMetadataCron, setProvidersMetadataCron] = useState("");
  const [providersMetadataEnabled, setProvidersMetadataEnabled] = useState(false);
  const [providersPostersCron, setProvidersPostersCron] = useState("");
  const [providersPostersEnabled, setProvidersPostersEnabled] = useState(false);
  const [providersSubtitlesCron, setProvidersSubtitlesCron] = useState("");
  const [providersSubtitlesEnabled, setProvidersSubtitlesEnabled] = useState(false);
  const [skipIntroCron, setSkipIntroCron] = useState("");
  const [skipIntroEnabled, setSkipIntroEnabled] = useState(false);

  const [metadataProvider, setMetadataProvider] = useState(NONE_PROVIDER);
  const [posterProvider, setPosterProvider] = useState(NONE_PROVIDER);
  const [subtitleProvider, setSubtitleProvider] = useState(NONE_PROVIDER);
  const [subtitleLanguages, setSubtitleLanguages] = useState<string[]>([]);
  const [allowOverrideUserMetadata, setAllowOverrideUserMetadata] = useState(false);
  const [metadataApplyMode, setMetadataApplyMode] = useState("fill_missing");
  const [metadataWriteTarget, setMetadataWriteTarget] = useState("db");
  const [dialogWriteTarget, setDialogWriteTarget] = useState("db");
  const [allowFileWrites, setAllowFileWrites] = useState(true);
  const [remuxAsyncMb, setRemuxAsyncMb] = useState(DEFAULT_REMUX_ASYNC_MB);
  const [fileWritesSaveError, setFileWritesSaveError] = useState<string | null>(null);
  const [hydratedLibraryId, setHydratedLibraryId] = useState<string | null>(null);
  const [hydratedMaintenanceId, setHydratedMaintenanceId] = useState<string | null>(null);
  const [hydratedProvidersId, setHydratedProvidersId] = useState<string | null>(null);

  const librarySchema = useMemo(
    () =>
      z.object({
        name: z
          .string()
          .trim()
          .min(1, { error: t("validation.required") }),
        type: z.enum(["film", "series", "music"], { error: t("validation.required") }),
      }),
    [t],
  );
  type LibrarySettingsValues = z.infer<typeof librarySchema>;
  type LibraryFormValues = { name: string; type: LibrarySettingsValues["type"] | "" };

  const libraryForm = useForm<LibraryFormValues, unknown, LibrarySettingsValues>({
    resolver: zodResolver(librarySchema) as Resolver<
      LibraryFormValues,
      unknown,
      LibrarySettingsValues
    >,
    defaultValues: { name: "", type: "" },
  });
  useRetranslateFormErrors(libraryForm);

  // Hydrate once per library id. Object-identity sync skips when the list query is
  // already cached on first paint (common when navigating from /admin/libraries).
  if (library?.id === id && hydratedLibraryId !== id && isLibraryType(library.type)) {
    setHydratedLibraryId(id);
    libraryForm.reset({
      name: library.name?.trim() || library.slug || "",
      type: library.type,
    });
  }

  if (maintenanceQuery.data && hydratedMaintenanceId !== id) {
    setHydratedMaintenanceId(id);
    const actions = maintenanceQuery.data.actions ?? [];
    const metadata = actions.find((action) => action.action === METADATA_ACTION);
    const remap = actions.find((action) => action.action === METADATA_REMAP_ACTION);
    const thumbs = actions.find((action) => action.action === THUMBS_ACTION);
    const providersMetadata = actions.find((action) => action.action === PROVIDERS_METADATA_ACTION);
    const providersPosters = actions.find((action) => action.action === PROVIDERS_POSTERS_ACTION);
    const providersSubtitles = actions.find(
      (action) => action.action === PROVIDERS_SUBTITLES_ACTION,
    );
    const skipIntro = actions.find((action) => action.action === SKIP_INTRO_ACTION);
    setMetadataCron(metadata?.schedule?.cron ?? "");
    setMetadataEnabled(Boolean(metadata?.schedule?.enabled));
    setRemapCron(remap?.schedule?.cron ?? "");
    setRemapEnabled(Boolean(remap?.schedule?.enabled));
    setThumbsCron(thumbs?.schedule?.cron ?? "");
    setThumbsEnabled(Boolean(thumbs?.schedule?.enabled));
    setProvidersMetadataCron(providersMetadata?.schedule?.cron ?? "");
    setProvidersMetadataEnabled(Boolean(providersMetadata?.schedule?.enabled));
    setProvidersPostersCron(providersPosters?.schedule?.cron ?? "");
    setProvidersPostersEnabled(Boolean(providersPosters?.schedule?.enabled));
    setProvidersSubtitlesCron(providersSubtitles?.schedule?.cron ?? "");
    setProvidersSubtitlesEnabled(Boolean(providersSubtitles?.schedule?.enabled));
    setSkipIntroCron(skipIntro?.schedule?.cron ?? "");
    setSkipIntroEnabled(Boolean(skipIntro?.schedule?.enabled));
  }

  if (providersQuery.data && hydratedProvidersId !== id) {
    setHydratedProvidersId(id);
    const settings = providersQuery.data.settings;
    if (settings) {
      setMetadataProvider(settings.metadataProvider ?? NONE_PROVIDER);
      setPosterProvider(settings.posterProvider ?? NONE_PROVIDER);
      setSubtitleProvider(settings.subtitleProvider ?? NONE_PROVIDER);
      setSubtitleLanguages(settings.subtitleLanguages ?? []);
      setAllowOverrideUserMetadata(Boolean(settings.allowOverrideUserMetadata));
      setMetadataApplyMode(settings.metadataApplyMode ?? "fill_missing");
      setMetadataWriteTarget(settings.metadataWriteTarget ?? "db");
      setDialogWriteTarget(settings.dialogWriteTarget ?? "db");
      setAllowFileWrites(settings.allowFileWrites ?? true);
      setRemuxAsyncMb(settings.remuxAsyncMb ?? DEFAULT_REMUX_ASYNC_MB);
    }
  }

  const buildProvidersSaveBody = (
    overrides: Partial<ProvidersSaveBody> = {},
  ): ProvidersSaveBody => ({
    metadataProvider: overrides.metadataProvider ?? metadataProvider,
    posterProvider: overrides.posterProvider ?? posterProvider,
    subtitleProvider: overrides.subtitleProvider ?? subtitleProvider,
    subtitleLanguages: overrides.subtitleLanguages ?? subtitleLanguages,
    allowOverrideUserMetadata: overrides.allowOverrideUserMetadata ?? allowOverrideUserMetadata,
    metadataApplyMode: overrides.metadataApplyMode ?? metadataApplyMode,
    metadataWriteTarget: overrides.metadataWriteTarget ?? metadataWriteTarget,
    dialogWriteTarget: overrides.dialogWriteTarget ?? dialogWriteTarget,
    allowFileWrites: overrides.allowFileWrites ?? allowFileWrites,
    remuxAsyncMb: overrides.remuxAsyncMb ?? remuxAsyncMb,
  });

  const saveLibraryMutation = useMutation({
    mutationFn: async (values: LibrarySettingsValues) => {
      const response = await patchApiAdminLibrariesById({
        path: { id },
        body: { name: values.name, type: values.type },
      });
      if (response.error || !response.data) {
        throw new Error(t("admin.updateLibraryFailed"));
      }
      return response.data.library;
    },
    onSuccess: (updated) => {
      if (updated && isLibraryType(updated.type)) {
        libraryForm.reset({
          name: updated.name?.trim() || updated.slug || "",
          type: updated.type,
        });
      }
      void librariesQuery.refetch();
    },
  });

  const saveScheduleMutation = useMutation({
    mutationFn: async (schedules: ScheduleInput[]) => {
      const response = await patchApiAdminLibrariesByIdMaintenance({
        path: { id },
        body: { schedules },
      });
      if (response.error || !response.data) {
        throw new Error(t("admin.maintenanceSaveFailed"));
      }
      return response.data;
    },
    onSuccess: () => {
      void maintenanceQuery.refetch();
    },
  });

  const saveProvidersMutation = useMutation({
    mutationFn: async (body: ProvidersSaveBody) => {
      const response = await patchApiAdminLibrariesByIdProviders({
        path: { id },
        body: {
          metadataProvider:
            body.metadataProvider === NONE_PROVIDER ? undefined : body.metadataProvider,
          posterProvider: body.posterProvider === NONE_PROVIDER ? undefined : body.posterProvider,
          subtitleProvider:
            body.subtitleProvider === NONE_PROVIDER ? undefined : body.subtitleProvider,
          subtitleLanguages: body.subtitleLanguages,
          allowOverrideUserMetadata: body.allowOverrideUserMetadata,
          metadataApplyMode: body.metadataApplyMode,
          metadataWriteTarget: body.metadataWriteTarget,
          dialogWriteTarget: body.dialogWriteTarget,
          allowFileWrites: body.allowFileWrites,
          remuxAsyncMb: body.remuxAsyncMb,
        },
      });
      if (response.error || !response.data) {
        throw new Error(extractApiErrorMessage(response.error) ?? t("admin.providersSaveFailed"));
      }
      return response.data;
    },
    onSuccess: () => {
      void providersQuery.refetch();
    },
  });

  const runMutation = useMutation({
    mutationFn: async (action: string) => {
      const response = await postApiAdminMaintenanceByActionRun({
        path: { action },
        query: { libraryId: id },
      });
      if (response.error || !response.data) {
        throw new Error(t("admin.maintenanceRunFailed"));
      }
      return response.data;
    },
    onSuccess: () => {
      void maintenanceQuery.refetch();
      void queryClient.invalidateQueries({ queryKey: getApiAdminMaintenanceRunsQueryKey() });
    },
  });

  const cancelMutation = useMutation({
    mutationFn: async (runId: string) => {
      const response = await postApiAdminMaintenanceRunsByIdCancel({
        path: { id: runId },
      });
      if (response.error) {
        throw new Error(t("admin.maintenanceCancelFailed"));
      }
    },
    onSuccess: () => {
      void maintenanceQuery.refetch();
      void queryClient.invalidateQueries({ queryKey: getApiAdminMaintenanceRunsQueryKey() });
    },
  });

  const cancelForStatus = (status?: { running?: boolean; latestRun?: { id?: string } }) => {
    const runId = status?.running ? status.latestRun?.id : undefined;
    if (!runId) {
      return undefined;
    }

    return () => {
      cancelMutation.mutate(runId);
    };
  };

  const addRootMutation = useMutation({
    mutationFn: async (relPaths: string[]) => {
      for (const relPath of relPaths) {
        const response = await postApiAdminLibrariesByIdRoots({
          path: { id },
          body: { relPath },
        });
        if (response.error || !response.data) {
          throw new Error(extractApiErrorMessage(response.error) ?? t("admin.addFolderFailed"));
        }
      }
    },
    onSuccess: () => {
      setPickerOpen(false);
      setPickerSelected([]);
      void librariesQuery.refetch();
      void queryClient.invalidateQueries({ queryKey: getApiAdminFolderTreeQueryKey() });
    },
  });

  const removeRootMutation = useMutation({
    mutationFn: async (relPath: string) => {
      const response = await deleteApiAdminLibrariesByIdRoots({
        path: { id },
        query: { path: relPath },
      });
      if (response.error) {
        throw new Error(extractApiErrorMessage(response.error) ?? t("admin.removeFolderFailed"));
      }
    },
    onSuccess: () => {
      void librariesQuery.refetch();
    },
  });

  const deleteLibraryMutation = useMutation({
    mutationFn: async () => {
      const response = await deleteApiAdminLibrariesById({
        path: { id },
      });
      if (response.error) {
        throw new Error(extractApiErrorMessage(response.error) ?? t("admin.deleteLibraryFailed"));
      }
    },
    onSuccess: () => {
      void navigate("/admin/libraries");
    },
  });

  const saving =
    saveScheduleMutation.isPending ||
    saveProvidersMutation.isPending ||
    saveLibraryMutation.isPending;
  const running = runMutation.isPending;

  const saveMaintenance = async (
    schedule: ScheduleInput,
    setValidationError: (value: string | null) => void,
    providersBody?: Partial<ProvidersSaveBody>,
  ) => {
    setValidationError(null);

    try {
      if (providersBody) {
        await saveProvidersMutation.mutateAsync(buildProvidersSaveBody(providersBody));
      }
      await saveScheduleMutation.mutateAsync([schedule]);
    } catch (error) {
      setValidationError(translateApiError(error, t, { fallbackKey: "common.error" }));
    }
  };

  if (librariesQuery.isLoading || maintenanceQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full rounded-xl" />
      </div>
    );
  }

  if (!library) {
    return (
      <Alert variant="destructive">
        <AlertTitle>{t("admin.libraryNotFound")}</AlertTitle>
      </Alert>
    );
  }

  const actions = maintenanceQuery.data?.actions ?? [];
  const metadataStatus = actions.find((action) => action.action === METADATA_ACTION);
  const remapStatus = actions.find((action) => action.action === METADATA_REMAP_ACTION);
  const thumbsStatus = actions.find((action) => action.action === THUMBS_ACTION);
  const providersMetadataStatus = actions.find(
    (action) => action.action === PROVIDERS_METADATA_ACTION,
  );
  const providersPostersStatus = actions.find(
    (action) => action.action === PROVIDERS_POSTERS_ACTION,
  );
  const providersSubtitlesStatus = actions.find(
    (action) => action.action === PROVIDERS_SUBTITLES_ACTION,
  );
  const skipIntroStatus = actions.find((action) => action.action === SKIP_INTRO_ACTION);
  const available: ProviderAvailability = providersQuery.data?.available ?? {
    metadata: [],
    poster: [],
    subtitle: [],
  };
  const heading = library.name ?? library.slug;
  const roots = libraryRoots(library);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <Button variant="ghost" className="w-fit px-0" asChild>
          <Link to="/admin/libraries">
            <ArrowLeftIcon data-icon="inline-start" />
            {t("admin.backToLibraries")}
          </Link>
        </Button>
        <h1 className="text-2xl font-semibold tracking-tight">{heading}</h1>
        <p className="text-muted-foreground">{roots.join(", ") || t("admin.noFolders")}</p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className={LIBRARY_CARD_TITLE_CLASS}>
            {t("admin.librarySettingsTitle")}
          </CardTitle>
          <CardDescription>{t("admin.librarySettingsDescription")}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <form
            className="flex flex-col gap-4"
            onSubmit={libraryForm.handleSubmit((values) => {
              saveLibraryMutation.mutate(values);
            })}
          >
            <FieldGroup>
              <Field data-invalid={Boolean(libraryForm.formState.errors.name)}>
                <FieldLabel htmlFor="library-name">{t("admin.name")}</FieldLabel>
                <Input
                  id="library-name"
                  aria-invalid={Boolean(libraryForm.formState.errors.name)}
                  {...libraryForm.register("name")}
                />
                <FieldDescription>{t("admin.libraryNameHelp")}</FieldDescription>
                <FieldError errors={[libraryForm.formState.errors.name]} />
              </Field>
              <Field data-invalid={Boolean(libraryForm.formState.errors.type)}>
                <div className="flex items-center gap-2">
                  <FieldLabel>{t("admin.type")}</FieldLabel>
                  <FieldHelp label={t("admin.libraryTypeHelp")}>
                    {t("admin.libraryTypeTooltip")}
                  </FieldHelp>
                </div>
                <Controller
                  control={libraryForm.control}
                  name="type"
                  render={({ field }) => (
                    <Select value={field.value} onValueChange={field.onChange}>
                      <SelectTrigger
                        className="w-full md:w-52"
                        aria-invalid={Boolean(libraryForm.formState.errors.type)}
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          {LIBRARY_TYPES.map((libraryType) => (
                            <SelectItem key={libraryType} value={libraryType}>
                              {t(libraryTypeLabelKey(libraryType))}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  )}
                />
                <FieldError errors={[libraryForm.formState.errors.type]} />
              </Field>
            </FieldGroup>
            <Button className="w-fit" type="submit" disabled={saveLibraryMutation.isPending}>
              {saveLibraryMutation.isPending ? <Spinner data-icon="inline-start" /> : null}
              {t("admin.saveLibrary")}
            </Button>
            {saveLibraryMutation.isError ? (
              <Alert variant="destructive">
                <AlertTitle>{t("admin.updateLibraryFailed")}</AlertTitle>
                <AlertDescription>
                  {saveLibraryMutation.error instanceof Error
                    ? translateApiError(saveLibraryMutation.error, t, {
                        fallbackKey: "common.error",
                      })
                    : t("common.error")}
                </AlertDescription>
              </Alert>
            ) : null}
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <CardTitle className={LIBRARY_CARD_TITLE_CLASS}>
              {t("admin.libraryFoldersTitle")}
            </CardTitle>
            <FieldHelp label={t("admin.folderTreeHelpLabel")}>
              {t("admin.folderTreeHelp")}
            </FieldHelp>
          </div>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {roots.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("admin.noFolders")}</p>
          ) : (
            <ul className="flex flex-col gap-2">
              {roots.map((root) => (
                <li key={root} className="flex items-center justify-between gap-3">
                  <Badge variant="outline">{root}</Badge>
                  <Button
                    variant="outline"
                    disabled={removeRootMutation.isPending}
                    onClick={() => {
                      removeRootMutation.mutate(root);
                    }}
                  >
                    {t("admin.removeFolder")}
                  </Button>
                </li>
              ))}
            </ul>
          )}
          <Button
            className="w-fit"
            variant="outline"
            onClick={() => {
              setPickerSelected([]);
              setPickerOpen(true);
            }}
          >
            <FolderPlusIcon data-icon="inline-start" />
            {t("admin.addFolder")}
          </Button>
          {addRootMutation.isError || removeRootMutation.isError ? (
            <Alert variant="destructive">
              <AlertTitle>{t("common.error")}</AlertTitle>
              <AlertDescription>
                {(addRootMutation.error ?? removeRootMutation.error) instanceof Error
                  ? ((addRootMutation.error ?? removeRootMutation.error) as Error).message
                  : t("common.error")}
              </AlertDescription>
            </Alert>
          ) : null}
        </CardContent>
      </Card>

      <Dialog
        open={pickerOpen}
        onOpenChange={(open) => {
          setPickerOpen(open);
          if (!open) {
            setPickerSelected([]);
            addRootMutation.reset();
          }
        }}
      >
        <DialogContent className="flex max-h-[90vh] flex-col sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t("admin.folderPickerTitle")}</DialogTitle>
            <DialogDescription>{t("admin.folderPickerDescription")}</DialogDescription>
          </DialogHeader>
          <div className="flex min-h-0 flex-col gap-3">
            {pickerOpen ? (
              <FolderTreePicker
                currentLibraryId={id}
                selected={pickerSelected}
                onSelectedChange={setPickerSelected}
              />
            ) : null}
            {pickerSelected.length > 0 ? (
              <div className="flex flex-wrap gap-2">
                {pickerSelected.map((root) => (
                  <Badge key={root} variant="secondary">
                    {root}
                  </Badge>
                ))}
              </div>
            ) : null}
            {addRootMutation.isError ? (
              <Alert variant="destructive">
                <AlertTitle>{t("admin.addFolderFailed")}</AlertTitle>
                <AlertDescription>
                  {addRootMutation.error instanceof Error
                    ? translateApiError(addRootMutation.error, t, { fallbackKey: "common.error" })
                    : t("common.error")}
                </AlertDescription>
              </Alert>
            ) : null}
          </div>
          <DialogFooter>
            <Button
              disabled={pickerSelected.length === 0 || addRootMutation.isPending}
              onClick={() => {
                addRootMutation.mutate(pickerSelected);
              }}
            >
              {addRootMutation.isPending ? <Spinner data-icon="inline-start" /> : null}
              {t("admin.addFolder")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <MaintenanceActionCard
        title={t("admin.metadataScanTitle")}
        description={t("admin.metadataScanDescription")}
        cron={metadataCron}
        enabled={metadataEnabled}
        status={metadataStatus}
        saving={saving}
        running={Boolean(metadataStatus?.running) || running}
        onSave={(values) => {
          setMetadataCron(values.cron);
          setMetadataEnabled(values.enabled);
          void saveMaintenance(
            {
              action: METADATA_ACTION,
              cron: values.cron,
              enabled: values.enabled,
            },
            () => undefined,
          );
        }}
        onRun={() => {
          runMutation.mutate(METADATA_ACTION);
        }}
        canceling={cancelMutation.isPending}
        onCancel={cancelForStatus(metadataStatus)}
      />

      <MaintenanceActionCard
        title={t("admin.metadataRemapTitle")}
        description={t("admin.metadataRemapDescription")}
        cron={remapCron}
        enabled={remapEnabled}
        status={remapStatus}
        saving={saving}
        running={Boolean(remapStatus?.running) || running}
        onSave={(values) => {
          setRemapCron(values.cron);
          setRemapEnabled(values.enabled);
          void saveMaintenance(
            {
              action: METADATA_REMAP_ACTION,
              cron: values.cron,
              enabled: values.enabled,
            },
            () => undefined,
          );
        }}
        onRun={() => {
          runMutation.mutate(METADATA_REMAP_ACTION);
        }}
        canceling={cancelMutation.isPending}
        onCancel={cancelForStatus(remapStatus)}
      />

      <MaintenanceActionCard
        title={t("admin.thumbnailsWarmTitle")}
        description={t("admin.thumbnailsWarmDescription")}
        cron={thumbsCron}
        enabled={thumbsEnabled}
        status={thumbsStatus}
        saving={saving}
        running={Boolean(thumbsStatus?.running) || running}
        onSave={(values) => {
          setThumbsCron(values.cron);
          setThumbsEnabled(values.enabled);
          void saveMaintenance(
            {
              action: THUMBS_ACTION,
              cron: values.cron,
              enabled: values.enabled,
            },
            () => undefined,
          );
        }}
        onRun={() => {
          runMutation.mutate(THUMBS_ACTION);
        }}
        canceling={cancelMutation.isPending}
        onCancel={cancelForStatus(thumbsStatus)}
      />

      {library?.type === "series" ? (
        <MaintenanceActionCard
          title={t("admin.skipIntroDetectTitle")}
          description={t("admin.skipIntroDetectDescription")}
          cron={skipIntroCron}
          enabled={skipIntroEnabled}
          status={skipIntroStatus}
          saving={saving}
          running={Boolean(skipIntroStatus?.running) || running}
          onSave={(values) => {
            setSkipIntroCron(values.cron);
            setSkipIntroEnabled(values.enabled);
            void saveMaintenance(
              {
                action: SKIP_INTRO_ACTION,
                cron: values.cron,
                enabled: values.enabled,
              },
              () => undefined,
            );
          }}
          onRun={() => {
            runMutation.mutate(SKIP_INTRO_ACTION);
          }}
          canceling={cancelMutation.isPending}
          onCancel={cancelForStatus(skipIntroStatus)}
        />
      ) : null}

      {supportsProviders ? (
        <LibraryFileWritesCard
          dialogWriteTarget={dialogWriteTarget}
          allowFileWrites={allowFileWrites}
          remuxAsyncMb={remuxAsyncMb}
          saving={saveProvidersMutation.isPending}
          saveError={fileWritesSaveError}
          onSave={(values) => {
            setFileWritesSaveError(null);
            setDialogWriteTarget(values.dialogWriteTarget);
            setAllowFileWrites(values.allowFileWrites);
            setRemuxAsyncMb(values.remuxAsyncMb);
            void saveProvidersMutation.mutateAsync(buildProvidersSaveBody(values), {
              onError: (error) => {
                setFileWritesSaveError(
                  translateApiError(error, t, { fallbackKey: "admin.providersSaveFailed" }),
                );
              },
              onSuccess: () => {
                setFileWritesSaveError(null);
              },
            });
          }}
        />
      ) : null}

      {supportsProviders ? (
        <ProviderTaskCard
          title={t("admin.providersMetadataCardTitle")}
          description={t("admin.providersMetadataCardDescription")}
          providerLabel={t("admin.providersMetadataSlot")}
          providerValue={metadataProvider}
          providerOptions={available.metadata ?? []}
          noneLabel={t("admin.providersNone")}
          cron={providersMetadataCron}
          enabled={providersMetadataEnabled}
          status={providersMetadataStatus}
          saving={saving}
          running={Boolean(providersMetadataStatus?.running) || running}
          saveError={providersMetadataValidationError}
          metadataWriteTarget={metadataWriteTarget}
          metadataApplyMode={metadataApplyMode}
          allowOverrideUserMetadata={allowOverrideUserMetadata}
          onSave={(values: ProviderTaskValues) => {
            setMetadataProvider(values.provider);
            setProvidersMetadataCron(values.cron);
            setProvidersMetadataEnabled(values.enabled);
            if (values.metadataWriteTarget) {
              setMetadataWriteTarget(values.metadataWriteTarget);
            }
            if (values.metadataApplyMode) {
              setMetadataApplyMode(values.metadataApplyMode);
            }
            if (typeof values.allowOverrideUserMetadata === "boolean") {
              setAllowOverrideUserMetadata(values.allowOverrideUserMetadata);
            }
            void saveMaintenance(
              {
                action: PROVIDERS_METADATA_ACTION,
                cron: values.cron,
                enabled: values.enabled,
              },
              setProvidersMetadataValidationError,
              {
                metadataProvider: values.provider,
                posterProvider,
                subtitleProvider,
                subtitleLanguages,
                allowOverrideUserMetadata:
                  values.allowOverrideUserMetadata ?? allowOverrideUserMetadata,
                metadataApplyMode: values.metadataApplyMode ?? metadataApplyMode,
                metadataWriteTarget: values.metadataWriteTarget ?? metadataWriteTarget,
              },
            );
          }}
          onRun={() => {
            runMutation.mutate(PROVIDERS_METADATA_ACTION);
          }}
          canceling={cancelMutation.isPending}
          onCancel={cancelForStatus(providersMetadataStatus)}
        />
      ) : null}

      {supportsProviders ? (
        <ProviderTaskCard
          title={t("admin.providersPosterCardTitle")}
          description={t("admin.providersPosterCardDescription")}
          providerLabel={t("admin.providersPosterSlot")}
          providerValue={posterProvider}
          providerOptions={available.poster ?? []}
          noneLabel={t("admin.providersNone")}
          cron={providersPostersCron}
          enabled={providersPostersEnabled}
          status={providersPostersStatus}
          saving={saving}
          running={Boolean(providersPostersStatus?.running) || running}
          saveError={providersPostersValidationError}
          onSave={(values: ProviderTaskValues) => {
            setPosterProvider(values.provider);
            setProvidersPostersCron(values.cron);
            setProvidersPostersEnabled(values.enabled);
            void saveMaintenance(
              {
                action: PROVIDERS_POSTERS_ACTION,
                cron: values.cron,
                enabled: values.enabled,
              },
              setProvidersPostersValidationError,
              {
                metadataProvider,
                posterProvider: values.provider,
                subtitleProvider,
                subtitleLanguages,
                allowOverrideUserMetadata,
                metadataApplyMode,
                metadataWriteTarget,
              },
            );
          }}
          onRun={() => {
            runMutation.mutate(PROVIDERS_POSTERS_ACTION);
          }}
          canceling={cancelMutation.isPending}
          onCancel={cancelForStatus(providersPostersStatus)}
        />
      ) : null}

      {supportsProviders ? (
        <ProviderTaskCard
          title={t("admin.providersSubtitlesCardTitle")}
          description={t("admin.providersSubtitlesCardDescription")}
          providerLabel={t("admin.providersSubtitleSlot")}
          providerValue={subtitleProvider}
          providerOptions={available.subtitle ?? []}
          noneLabel={t("admin.providersNone")}
          cron={providersSubtitlesCron}
          enabled={providersSubtitlesEnabled}
          status={providersSubtitlesStatus}
          saving={saving}
          running={Boolean(providersSubtitlesStatus?.running) || running}
          saveError={providersSubtitlesValidationError}
          subtitleLanguages={subtitleLanguages}
          requireSubtitleLanguages
          onSave={(values: ProviderTaskValues) => {
            const nextLanguages =
              values.provider === NONE_PROVIDER ? [] : (values.subtitleLanguages ?? []);
            setSubtitleProvider(values.provider);
            setProvidersSubtitlesCron(values.cron);
            setProvidersSubtitlesEnabled(values.enabled);
            setSubtitleLanguages(nextLanguages);
            void saveMaintenance(
              {
                action: PROVIDERS_SUBTITLES_ACTION,
                cron: values.cron,
                enabled: values.enabled,
              },
              setProvidersSubtitlesValidationError,
              {
                metadataProvider,
                posterProvider,
                subtitleProvider: values.provider,
                subtitleLanguages: nextLanguages,
                allowOverrideUserMetadata,
                metadataApplyMode,
                metadataWriteTarget,
              },
            );
          }}
          onRun={() => {
            runMutation.mutate(PROVIDERS_SUBTITLES_ACTION);
          }}
          canceling={cancelMutation.isPending}
          onCancel={cancelForStatus(providersSubtitlesStatus)}
        />
      ) : null}

      {saveScheduleMutation.isError || runMutation.isError || cancelMutation.isError ? (
        <Alert variant="destructive">
          <AlertTitle>{t("common.error")}</AlertTitle>
          <AlertDescription>
            {(saveScheduleMutation.error ?? runMutation.error ?? cancelMutation.error) instanceof
            Error
              ? ((saveScheduleMutation.error ?? runMutation.error ?? cancelMutation.error) as Error)
                  .message
              : t("common.error")}
          </AlertDescription>
        </Alert>
      ) : null}

      <ConfirmActionButton
        label={t("admin.deleteLibrary")}
        title={t("admin.deleteLibraryTitle")}
        description={t("admin.deleteLibraryDescription")}
        variant="destructive"
        pending={deleteLibraryMutation.isPending}
        onConfirm={() => {
          deleteLibraryMutation.mutate();
        }}
      >
        <Trash2Icon data-icon="inline-start" />
      </ConfirmActionButton>
    </div>
  );
}
