import { useEffect, useMemo } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { z } from "zod";

import { getApiMePlaybackPreferencesOptions } from "@/client/@tanstack/react-query.gen";
import { patchApiMePlaybackPreferences } from "@/client/sdk.gen";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { extractApiErrorMessage, translateApiError } from "@/lib/api-error";

export function PlayerFeatureToggles() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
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
  type Values = z.infer<typeof schema>;

  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      autoSkipIntro: false,
      autoNextEpisode: false,
    },
  });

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
    mutationFn: async (values: Values) => {
      const response = await patchApiMePlaybackPreferences({
        body: {
          autoSkipIntro: values.autoSkipIntro,
          autoNextEpisode: values.autoNextEpisode,
        },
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
      void queryClient.invalidateQueries({
        queryKey: getApiMePlaybackPreferencesOptions().queryKey,
      });
    },
  });

  return (
    <Card className="h-full">
      <CardHeader>
        <CardTitle className="text-lg">{t("account.playerFeatures")}</CardTitle>
        <CardDescription>{t("account.playerFeaturesDescription")}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="flex flex-col gap-4"
          onSubmit={form.handleSubmit((values) => {
            saveMutation.reset();
            saveMutation.mutate(values);
          })}
        >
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
          <Button type="submit" disabled={saveMutation.isPending || prefsQuery.isLoading}>
            {saveMutation.isPending ? <Spinner data-icon="inline-start" /> : null}
            {t("common.save")}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
