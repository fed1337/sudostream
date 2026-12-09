import { useEffect, useMemo, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon, ChevronUpIcon } from "lucide-react";
import { z } from "zod";

import { getApiMePlaybackPreferencesOptions } from "@/client/@tanstack/react-query.gen";
import { patchApiMePlaybackPreferences } from "@/client/sdk.gen";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { extractApiErrorMessage, translateApiError } from "@/lib/api-error";
import {
  audioLanguageLabel,
  audioLanguageOptions,
  type AudioLanguageOption,
} from "@/lib/audio-languages";
import { localeCode } from "@/lib/i18n";
import { cn } from "@/lib/utils";

const LIST_HEIGHT_CLASS = "h-64";

export function PlaybackSettingsSection() {
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();
  const uiLocale = localeCode(i18n.resolvedLanguage ?? i18n.language);
  const catalog = useMemo(() => audioLanguageOptions(uiLocale), [uiLocale]);

  const prefsQuery = useQuery({
    ...getApiMePlaybackPreferencesOptions(),
  });

  const schema = useMemo(
    () =>
      z.object({
        autoSkipIntro: z.boolean(),
        autoNextEpisode: z.boolean(),
      }),
    [],
  );
  type FeatureValues = z.infer<typeof schema>;

  const form = useForm<FeatureValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      autoSkipIntro: false,
      autoNextEpisode: false,
    },
  });

  const serverEnabled = prefsQuery.data?.audioLanguages ?? [];
  const [draftEnabled, setDraftEnabled] = useState<string[] | null>(null);
  const enabled = draftEnabled ?? serverEnabled;
  const [selectedEnabled, setSelectedEnabled] = useState<string[]>([]);
  const [selectedAvailable, setSelectedAvailable] = useState<string[]>([]);
  const [availableFilter, setAvailableFilter] = useState("");

  useEffect(() => {
    const data = prefsQuery.data;
    if (!data) {
      return;
    }
    form.reset({
      autoSkipIntro: Boolean(data.autoSkipIntro),
      autoNextEpisode: Boolean(data.autoNextEpisode),
    });
  }, [prefsQuery.data, form]);

  const updateEnabled = (updater: (prev: string[]) => string[]) => {
    setDraftEnabled((prev) => updater(prev ?? serverEnabled));
  };

  const enabledSet = useMemo(() => new Set(enabled), [enabled]);

  const availableOptions = useMemo(() => {
    const query = availableFilter.trim().toLowerCase();
    return catalog.filter((option) => {
      if (enabledSet.has(option.code)) {
        return false;
      }
      if (!query) {
        return true;
      }
      return option.code.includes(query) || option.label.toLowerCase().includes(query);
    });
  }, [catalog, enabledSet, availableFilter]);

  const saveMutation = useMutation({
    mutationFn: async (payload: {
      audioLanguages: string[];
      autoSkipIntro: boolean;
      autoNextEpisode: boolean;
    }) => {
      const response = await patchApiMePlaybackPreferences({
        body: payload,
      });
      if (response.error || !response.data) {
        throw new Error(
          extractApiErrorMessage(response.error) ?? t("account.playbackPreferencesSaveFailed"),
        );
      }
      return response.data;
    },
    onSuccess: (data) => {
      form.reset({
        autoSkipIntro: Boolean(data.autoSkipIntro),
        autoNextEpisode: Boolean(data.autoNextEpisode),
      });
      setDraftEnabled(null);
      setSelectedEnabled([]);
      setSelectedAvailable([]);
      void queryClient.invalidateQueries({
        queryKey: getApiMePlaybackPreferencesOptions().queryKey,
      });
    },
  });

  const toggleCode = (list: string[], code: string, on: boolean) => {
    if (on) {
      return list.includes(code) ? list : [...list, code];
    }
    return list.filter((item) => item !== code);
  };

  const moveSelectedToEnabled = () => {
    if (selectedAvailable.length === 0) {
      return;
    }
    const ordered = availableOptions
      .map((option) => option.code)
      .filter((code) => selectedAvailable.includes(code));
    updateEnabled((prev) => [...prev, ...ordered.filter((code) => !prev.includes(code))]);
    setSelectedAvailable([]);
    setSelectedEnabled([]);
  };

  const moveSelectedToAvailable = () => {
    if (selectedEnabled.length === 0) {
      return;
    }
    updateEnabled((prev) => prev.filter((code) => !selectedEnabled.includes(code)));
    setSelectedEnabled([]);
    setSelectedAvailable([]);
  };

  const moveEnabled = (direction: -1 | 1) => {
    if (selectedEnabled.length !== 1) {
      return;
    }
    const code = selectedEnabled[0];
    if (!code) {
      return;
    }
    updateEnabled((prev) => {
      const index = prev.indexOf(code);
      const nextIndex = index + direction;
      if (index < 0 || nextIndex < 0 || nextIndex >= prev.length) {
        return prev;
      }
      const next = [...prev];
      const [item] = next.splice(index, 1);
      if (item === undefined) {
        return prev;
      }
      next.splice(nextIndex, 0, item);
      return next;
    });
  };

  const canMoveUp = selectedEnabled.length === 1 && enabled.indexOf(selectedEnabled[0] ?? "") > 0;
  const canMoveDown =
    selectedEnabled.length === 1 &&
    enabled.indexOf(selectedEnabled[0] ?? "") >= 0 &&
    enabled.indexOf(selectedEnabled[0] ?? "") < enabled.length - 1;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-lg">{t("account.playbackPreferences")}</CardTitle>
        <CardDescription>{t("account.playbackPreferencesDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-8">
        {saveMutation.isError ? (
          <Alert variant="destructive">
            <AlertTitle>{t("account.playbackPreferencesSaveFailed")}</AlertTitle>
            <AlertDescription>
              {translateApiError(saveMutation.error, t, {
                fallbackKey: "account.playbackPreferencesSaveFailed",
              })}
            </AlertDescription>
          </Alert>
        ) : null}
        {saveMutation.isSuccess ? (
          <Alert variant="success">
            <AlertTitle>{t("account.playbackPreferencesSaveSuccess")}</AlertTitle>
          </Alert>
        ) : null}

        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h3 className="text-base font-medium">{t("account.playerFeatures")}</h3>
            <p className="text-sm text-muted-foreground md:text-base">
              {t("account.playerFeaturesDescription")}
            </p>
          </div>
          <FieldGroup>
            <Field orientation="horizontal">
              <div className="flex items-center gap-2">
                <Controller
                  control={form.control}
                  name="autoSkipIntro"
                  render={({ field }) => (
                    <Switch
                      id="auto-skip-intro"
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  )}
                />
                <FieldLabel htmlFor="auto-skip-intro">{t("account.autoSkipIntro")}</FieldLabel>
              </div>
            </Field>
            <FieldDescription>{t("account.autoSkipIntroDescription")}</FieldDescription>

            <Field orientation="horizontal">
              <div className="flex items-center gap-2">
                <Controller
                  control={form.control}
                  name="autoNextEpisode"
                  render={({ field }) => (
                    <Switch
                      id="auto-next-episode"
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  )}
                />
                <FieldLabel htmlFor="auto-next-episode">{t("account.autoNextEpisode")}</FieldLabel>
              </div>
            </Field>
            <FieldDescription>{t("account.autoNextEpisodeDescription")}</FieldDescription>
          </FieldGroup>
        </section>

        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h3 className="text-base font-medium">{t("account.audioLanguages")}</h3>
            <p className="text-sm text-muted-foreground md:text-base">
              {t("account.audioLanguagesDescription")}
            </p>
          </div>
          <FieldDescription>{t("account.audioLanguagesHint")}</FieldDescription>

          <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] md:items-stretch">
            <LanguageCheckboxList
              title={t("account.audioLanguagesEnabled")}
              emptyLabel={t("account.audioLanguagesEnabledEmpty")}
              codes={enabled}
              catalog={catalog}
              selected={selectedEnabled}
              disabled={prefsQuery.isLoading}
              onToggle={(code, on) => {
                setSelectedEnabled((prev) => toggleCode(prev, code, on));
              }}
            />

            <div className="flex flex-row justify-center gap-1 md:flex-col md:justify-center">
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label={t("account.audioLanguagesAdd")}
                disabled={selectedAvailable.length === 0 || prefsQuery.isLoading}
                onClick={moveSelectedToEnabled}
              >
                <ChevronRightIcon className="rtl:rotate-180" />
              </Button>
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label={t("account.audioLanguagesRemove")}
                disabled={selectedEnabled.length === 0 || prefsQuery.isLoading}
                onClick={moveSelectedToAvailable}
              >
                <ChevronLeftIcon className="rtl:rotate-180" />
              </Button>
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label={t("account.audioLanguagesMoveUp")}
                disabled={!canMoveUp || prefsQuery.isLoading}
                onClick={() => {
                  moveEnabled(-1);
                }}
              >
                <ChevronUpIcon />
              </Button>
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label={t("account.audioLanguagesMoveDown")}
                disabled={!canMoveDown || prefsQuery.isLoading}
                onClick={() => {
                  moveEnabled(1);
                }}
              >
                <ChevronDownIcon />
              </Button>
            </div>

            <div className="flex min-w-0 flex-col gap-2">
              <Field className="gap-1.5">
                <FieldLabel htmlFor="audio-lang-filter">
                  {t("account.audioLanguagesAvailable")}
                </FieldLabel>
                <Input
                  id="audio-lang-filter"
                  value={availableFilter}
                  onChange={(event) => {
                    setAvailableFilter(event.target.value);
                  }}
                  placeholder={t("account.audioLanguagesFilterPlaceholder")}
                  disabled={prefsQuery.isLoading}
                />
              </Field>
              <LanguageCheckboxList
                title={null}
                emptyLabel={t("account.audioLanguagesAvailableEmpty")}
                codes={availableOptions.map((option) => option.code)}
                catalog={catalog}
                selected={selectedAvailable}
                disabled={prefsQuery.isLoading}
                onToggle={(code, on) => {
                  setSelectedAvailable((prev) => toggleCode(prev, code, on));
                }}
              />
            </div>
          </div>
        </section>

        <Button
          type="button"
          disabled={saveMutation.isPending || prefsQuery.isLoading}
          onClick={() => {
            const features = form.getValues();
            saveMutation.reset();
            saveMutation.mutate({
              audioLanguages: enabled,
              autoSkipIntro: features.autoSkipIntro,
              autoNextEpisode: features.autoNextEpisode,
            });
          }}
        >
          {saveMutation.isPending ? <Spinner data-icon="inline-start" /> : null}
          {t("common.save")}
        </Button>
      </CardContent>
    </Card>
  );
}

function LanguageCheckboxList({
  title,
  emptyLabel,
  codes,
  catalog,
  selected,
  disabled,
  onToggle,
}: {
  title: string | null;
  emptyLabel: string;
  codes: string[];
  catalog: readonly AudioLanguageOption[];
  selected: string[];
  disabled?: boolean;
  onToggle: (code: string, on: boolean) => void;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {title ? <FieldLabel>{title}</FieldLabel> : null}
      <div className={cn(LIST_HEIGHT_CLASS, "overflow-y-auto rounded-md border bg-background p-2")}>
        {codes.length === 0 ? (
          <p className="px-1 py-2 text-sm text-muted-foreground md:text-base">{emptyLabel}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {codes.map((code, index) => {
              const id = `audio-lang-${title ?? "available"}-${code}`;
              const checked = selected.includes(code);
              const label = audioLanguageLabel(code, catalog);
              return (
                <li key={code}>
                  <label
                    htmlFor={id}
                    className={cn(
                      "flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-muted/50 md:text-base",
                      checked && "bg-muted",
                    )}
                  >
                    <Checkbox
                      id={id}
                      checked={checked}
                      disabled={disabled}
                      onCheckedChange={(value) => {
                        onToggle(code, value === true);
                      }}
                    />
                    <span className="min-w-0 flex-1 truncate">
                      {title ? (
                        <span className="text-muted-foreground tabular-nums">{index + 1}. </span>
                      ) : null}
                      {label}
                      <span className="text-muted-foreground"> ({code})</span>
                    </span>
                  </label>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </div>
  );
}
