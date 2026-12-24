import { useEffect, useMemo, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { z } from "zod";

import { getApiMePlaybackPreferencesOptions } from "@/client/@tanstack/react-query.gen";
import { patchApiMePlaybackPreferences } from "@/client/sdk.gen";
import { LanguagePriorityPicker } from "@/components/account/language-priority-picker";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { useRetranslateFormErrors } from "@/hooks/use-retranslate-form-errors";
import { extractApiErrorMessage, translateApiError } from "@/lib/api-error";
import { audioLanguageOptions } from "@/lib/audio-languages";
import { localeCode } from "@/lib/i18n";
import { normalizeSubtitleMode, type SubtitleMode } from "@/lib/subtitle-preferences";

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
  useRetranslateFormErrors(form);

  const serverAudio = prefsQuery.data?.audioLanguages ?? [];
  const serverSubtitles = prefsQuery.data?.subtitleLanguages ?? [];
  const serverSubtitleMode = normalizeSubtitleMode(prefsQuery.data?.subtitleMode);
  const [draftAudio, setDraftAudio] = useState<string[] | null>(null);
  const [draftSubtitles, setDraftSubtitles] = useState<string[] | null>(null);
  const [draftSubtitleMode, setDraftSubtitleMode] = useState<SubtitleMode | null>(null);
  const audioLanguages = draftAudio ?? serverAudio;
  const subtitleLanguages = draftSubtitles ?? serverSubtitles;
  const subtitleMode = draftSubtitleMode ?? serverSubtitleMode;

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

  const saveMutation = useMutation({
    mutationFn: async (payload: {
      audioLanguages: string[];
      subtitleLanguages: string[];
      autoSkipIntro: boolean;
      autoNextEpisode: boolean;
      subtitleMode: SubtitleMode;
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
      setDraftAudio(null);
      setDraftSubtitles(null);
      setDraftSubtitleMode(null);
      void queryClient.invalidateQueries({
        queryKey: getApiMePlaybackPreferencesOptions().queryKey,
      });
    },
  });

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
          <LanguagePriorityPicker
            catalog={catalog}
            enabled={audioLanguages}
            onChange={setDraftAudio}
            disabled={prefsQuery.isLoading}
            filterId="audio-lang-filter"
            hint={t("account.audioLanguagesHint")}
          />
        </section>

        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h3 className="text-base font-medium">{t("account.subtitlePreferences")}</h3>
            <p className="text-sm text-muted-foreground md:text-base">
              {t("account.subtitlePreferencesDescription")}
            </p>
          </div>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="subtitle-mode">{t("account.subtitleMode")}</FieldLabel>
              <Select
                value={subtitleMode}
                disabled={prefsQuery.isLoading}
                onValueChange={(value) => {
                  setDraftSubtitleMode(normalizeSubtitleMode(value));
                }}
              >
                <SelectTrigger id="subtitle-mode" className="w-full md:max-w-md">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="off">{t("account.subtitleModeOff")}</SelectItem>
                    <SelectItem value="forceOff">{t("account.subtitleModeForceOff")}</SelectItem>
                    <SelectItem value="prefer">{t("account.subtitleModePrefer")}</SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
              <FieldDescription>
                {subtitleMode === "forceOff"
                  ? t("account.subtitleModeForceOffDescription")
                  : subtitleMode === "prefer"
                    ? t("account.subtitleModePreferDescription")
                    : t("account.subtitleModeOffDescription")}
              </FieldDescription>
            </Field>
          </FieldGroup>

          {subtitleMode === "prefer" ? (
            <div className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <h4 className="text-sm font-medium md:text-base">
                  {t("account.subtitleLanguages")}
                </h4>
                <p className="text-sm text-muted-foreground md:text-base">
                  {t("account.subtitleLanguagesDescription")}
                </p>
              </div>
              <LanguagePriorityPicker
                catalog={catalog}
                enabled={subtitleLanguages}
                onChange={setDraftSubtitles}
                disabled={prefsQuery.isLoading}
                filterId="subtitle-lang-filter"
                hint={t("account.subtitleLanguagesHint")}
              />
            </div>
          ) : null}
        </section>

        <Button
          type="button"
          disabled={saveMutation.isPending || prefsQuery.isLoading}
          onClick={() => {
            const features = form.getValues();
            saveMutation.reset();
            saveMutation.mutate({
              audioLanguages,
              subtitleLanguages,
              autoSkipIntro: features.autoSkipIntro,
              autoNextEpisode: features.autoNextEpisode,
              subtitleMode,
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
