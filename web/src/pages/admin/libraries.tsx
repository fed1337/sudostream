import { useMemo, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm, type Resolver } from "react-hook-form";
import { z } from "zod";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { LibraryIcon, PlusIcon } from "lucide-react";

import type { Library } from "@/api/media";
import { libraryRoots } from "@/api/media";
import { getApiAdminLibrariesOptions } from "@/client/@tanstack/react-query.gen";
import { postApiAdminLibraries, postApiAdminLibrariesByIdRoots } from "@/client/sdk.gen";
import { FieldHelp } from "@/components/field-help";
import { FolderTreePicker } from "@/components/folder-tree-picker";
import { LibraryTypeBadge } from "@/components/library-type-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useRetranslateFormErrors } from "@/hooks/use-retranslate-form-errors";
import { extractApiErrorMessage, translateApiError } from "@/lib/api-error";
import { LIBRARY_TYPES, libraryTypeLabelKey } from "@/lib/library-types";

export default function AdminLibrariesPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [createOpen, setCreateOpen] = useState(false);
  const [selectedRoots, setSelectedRoots] = useState<string[]>([]);

  const createSchema = useMemo(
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
  type CreateValues = z.infer<typeof createSchema>;
  type CreateFormValues = { name: string; type: CreateValues["type"] | "" };

  const createForm = useForm<CreateFormValues, unknown, CreateValues>({
    resolver: zodResolver(createSchema) as Resolver<CreateFormValues, unknown, CreateValues>,
    defaultValues: { name: "", type: "" },
  });
  useRetranslateFormErrors(createForm);

  const librariesQuery = useQuery({
    ...getApiAdminLibrariesOptions(),
  });

  const createMutation = useMutation({
    mutationFn: async (values: CreateValues) => {
      const response = await postApiAdminLibraries({
        body: { name: values.name.trim(), type: values.type },
      });
      if (response.error || !response.data?.library?.id) {
        throw new Error(extractApiErrorMessage(response.error) ?? t("admin.createLibraryFailed"));
      }
      const library = response.data.library;
      const libraryId = library.id;
      if (!libraryId) {
        throw new Error(t("admin.createLibraryFailed"));
      }
      for (const relPath of selectedRoots) {
        const rootResponse = await postApiAdminLibrariesByIdRoots({
          path: { id: libraryId },
          body: { relPath },
        });
        if (rootResponse.error) {
          throw new Error(extractApiErrorMessage(rootResponse.error) ?? t("admin.addFolderFailed"));
        }
      }
      return library;
    },
    onSuccess: (library) => {
      setCreateOpen(false);
      createForm.reset({ name: "", type: "" });
      setSelectedRoots([]);
      void librariesQuery.refetch();
      if (library.id) {
        void navigate(`/admin/libraries/${library.id}`);
      }
    },
  });

  if (librariesQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full rounded-xl" />
      </div>
    );
  }

  const libraries = librariesQuery.data?.libraries ?? [];

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
        <div className="flex flex-col gap-2">
          <h1 className="text-2xl font-semibold tracking-tight">{t("admin.librariesTitle")}</h1>
          <p className="text-muted-foreground">{t("admin.librariesDescription")}</p>
        </div>
        <Button
          onClick={() => {
            setCreateOpen(true);
          }}
        >
          <PlusIcon data-icon="inline-start" />
          {t("admin.createLibrary")}
        </Button>
      </div>

      {libraries.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <LibraryIcon />
            </EmptyMedia>
            <EmptyTitle>{t("admin.emptyTitle")}</EmptyTitle>
            <EmptyDescription>{t("admin.emptyDescription")}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("admin.name")}</TableHead>
              <TableHead>{t("admin.folders")}</TableHead>
              <TableHead>{t("admin.type")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {libraries.map((library) => (
              <AdminLibraryRow key={library.id ?? library.slug} library={library} />
            ))}
          </TableBody>
        </Table>
      )}

      <Dialog
        open={createOpen}
        onOpenChange={(open) => {
          setCreateOpen(open);
          if (!open) {
            setSelectedRoots([]);
            createForm.reset({ name: "", type: "" });
            createMutation.reset();
          }
        }}
      >
        <DialogContent className="flex max-h-[90vh] flex-col sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t("admin.createLibrary")}</DialogTitle>
            <DialogDescription>{t("admin.createLibraryDescription")}</DialogDescription>
          </DialogHeader>
          <FieldGroup className="min-h-0 overflow-auto">
            <Field data-invalid={Boolean(createForm.formState.errors.name)}>
              <FieldLabel htmlFor="create-library-name">{t("admin.name")}</FieldLabel>
              <Input
                id="create-library-name"
                aria-invalid={Boolean(createForm.formState.errors.name)}
                {...createForm.register("name")}
              />
              <FieldError errors={[createForm.formState.errors.name]} />
            </Field>
            <Field data-invalid={Boolean(createForm.formState.errors.type)}>
              <div className="flex items-center gap-2">
                <FieldLabel htmlFor="create-library-type">{t("admin.type")}</FieldLabel>
                <FieldHelp label={t("admin.libraryTypeHelp")}>
                  {t("admin.libraryTypeTooltip")}
                </FieldHelp>
              </div>
              <Controller
                control={createForm.control}
                name="type"
                render={({ field }) => (
                  <Select value={field.value || undefined} onValueChange={field.onChange}>
                    <SelectTrigger
                      id="create-library-type"
                      className="w-full md:w-52"
                      aria-invalid={Boolean(createForm.formState.errors.type)}
                    >
                      <SelectValue placeholder={t("admin.libraryTypePlaceholder")} />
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
              <FieldError errors={[createForm.formState.errors.type]} />
            </Field>
            <Field>
              <div className="flex items-center gap-2">
                <FieldLabel>{t("admin.folders")}</FieldLabel>
                <FieldHelp label={t("admin.folderTreeHelpLabel")}>
                  {t("admin.folderTreeHelp")}
                </FieldHelp>
              </div>
              {createOpen ? (
                <FolderTreePicker selected={selectedRoots} onSelectedChange={setSelectedRoots} />
              ) : null}
              {selectedRoots.length > 0 ? (
                <div className="flex flex-wrap gap-2">
                  {selectedRoots.map((root) => (
                    <Badge key={root} variant="secondary">
                      {root}
                    </Badge>
                  ))}
                </div>
              ) : null}
            </Field>
          </FieldGroup>
          {createMutation.isError ? (
            <Alert variant="destructive">
              <AlertTitle>{t("admin.createLibraryFailed")}</AlertTitle>
              <AlertDescription>
                {createMutation.error instanceof Error
                  ? translateApiError(createMutation.error, t, {
                      fallbackKey: "admin.createLibraryFailed",
                    })
                  : t("common.error")}
              </AlertDescription>
            </Alert>
          ) : null}
          <DialogFooter>
            <Button
              disabled={createMutation.isPending}
              onClick={createForm.handleSubmit((values) => {
                createMutation.mutate(values);
              })}
            >
              {createMutation.isPending ? <Spinner data-icon="inline-start" /> : null}
              {t("admin.createLibrary")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function AdminLibraryRow({ library }: { library: Library }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const label = library.name ?? library.slug ?? library.relPath ?? "";
  const type = library.type;
  const folders = libraryRoots(library);
  const href = library.id ? `/admin/libraries/${library.id}` : undefined;

  return (
    <TableRow
      className={href ? "cursor-pointer" : undefined}
      tabIndex={href ? 0 : undefined}
      onClick={() => {
        if (href) {
          void navigate(href);
        }
      }}
      onKeyDown={(event) => {
        if (!href) {
          return;
        }
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          void navigate(href);
        }
      }}
    >
      <TableCell className="font-medium">{label}</TableCell>
      <TableCell>
        {folders.length === 0 ? (
          <span className="text-muted-foreground">{t("admin.noFolders")}</span>
        ) : (
          <div className="flex flex-wrap gap-1">
            {folders.map((root) => (
              <Badge key={root} variant="outline">
                {root}
              </Badge>
            ))}
          </div>
        )}
      </TableCell>
      <TableCell>
        <LibraryTypeBadge type={type} />
      </TableCell>
    </TableRow>
  );
}
