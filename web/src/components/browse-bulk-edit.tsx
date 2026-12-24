import { useMemo, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { z } from "zod";

import { patchMetadataBulk } from "@/api/metadata";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { useRetranslateFormErrors } from "@/hooks/use-retranslate-form-errors";
import { translateApiError } from "@/lib/api-error";

export function BrowseBulkEdit({
  open,
  paths,
  onOpenChange,
  onDone,
}: {
  open: boolean;
  paths: string[];
  onOpenChange: (open: boolean) => void;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const [target, setTarget] = useState<"library" | "file">("library");
  const [error, setError] = useState("");
  const bulkSchema = useMemo(
    () =>
      z.object({
        show: z.string(),
        season: z
          .string()
          .refine((value) => value.trim() === "" || Number.isFinite(Number(value)), {
            error: t("validation.number"),
          }),
        genres: z.string(),
      }),
    [t],
  );
  type BulkValues = z.infer<typeof bulkSchema>;
  const form = useForm<BulkValues>({
    resolver: zodResolver(bulkSchema),
    defaultValues: { show: "", season: "", genres: "" },
  });
  useRetranslateFormErrors(form);

  const save = form.handleSubmit(async (values) => {
    setError("");
    const fields: Record<string, string | number | string[] | null> = {};
    if (values.show.trim()) {
      fields.show = values.show.trim();
    }
    if (values.season.trim()) {
      fields.season = Number(values.season);
    }
    if (values.genres.trim()) {
      fields.genres = values.genres
        .split(/[,;|]/)
        .map((part) => part.trim())
        .filter(Boolean);
    }
    if (Object.keys(fields).length === 0) {
      onOpenChange(false);
      return;
    }
    try {
      const result = await patchMetadataBulk(paths, { target, fields });
      if (result.failed.length) {
        setError(t("browse.bulkEditPartial", { count: result.failed.length }));
      }
      onDone();
      if (!result.failed.length) {
        onOpenChange(false);
        form.reset();
      }
    } catch (caught) {
      setError(translateApiError(caught, t));
    }
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("browse.bulkEditTitle", { count: paths.length })}</DialogTitle>
          <DialogDescription>{t("browse.bulkEditHint")}</DialogDescription>
        </DialogHeader>
        <form className="flex flex-col gap-4" onSubmit={(event) => void save(event)}>
          <FieldGroup>
            <Field>
              <FieldLabel>{t("metadata.fieldShow")}</FieldLabel>
              <Input {...form.register("show")} />
            </Field>
            <Field>
              <FieldLabel>{t("metadata.fieldSeason")}</FieldLabel>
              <Input {...form.register("season")} inputMode="numeric" />
              <FieldError errors={[form.formState.errors.season]} />
            </Field>
            <Field>
              <FieldLabel>{t("metadata.fieldGenres")}</FieldLabel>
              <Input {...form.register("genres")} />
            </Field>
          </FieldGroup>
          {error ? <p className="text-sm text-destructive">{error}</p> : null}
          <DialogFooter className="flex-row items-center justify-between sm:justify-between">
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
            <Button type="submit" disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting ? <Spinner data-icon="inline-start" /> : null}
              {t("metadata.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
