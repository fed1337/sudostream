import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { FolderOpenIcon } from "lucide-react";

import { fetchLibraries } from "@/api/media";
import { LibraryCard } from "@/components/library-card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { translateApiError } from "@/lib/api-error";
import type { MediaSection } from "@/lib/media-section";

type LibrariesPageProps = {
  section: MediaSection;
};

export default function LibrariesPage({ section }: LibrariesPageProps) {
  const { t } = useTranslation();
  const librariesQuery = useQuery({
    queryKey: ["libraries"],
    queryFn: fetchLibraries,
  });

  if (librariesQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4 md:gap-6">
        <div className="flex flex-col gap-2">
          <Skeleton className="h-8 w-48" />
          <Skeleton className="h-4 w-80 max-w-full" />
        </div>
        <div className="grid grid-cols-1 gap-4 md:gap-5 lg:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          {Array.from({ length: 3 }).map((_, index) => (
            <Skeleton key={index} className="min-h-32 rounded-xl md:min-h-40" />
          ))}
        </div>
      </div>
    );
  }

  if (librariesQuery.isError) {
    return (
      <Alert variant="destructive">
        <AlertTitle>{t("common.error")}</AlertTitle>
        <AlertDescription>
          {translateApiError(librariesQuery.error, t, { fallbackKey: "common.error" })}
        </AlertDescription>
      </Alert>
    );
  }

  const libraries = (librariesQuery.data ?? []).filter((library) =>
    section === "audio"
      ? library.type === "music"
      : library.type === "film" || library.type === "series",
  );

  return (
    <div className="flex flex-col gap-4 md:gap-6">
      <div className="flex flex-col gap-1.5 md:gap-2">
        <h1 className="text-3xl font-semibold tracking-tight">
          {section === "audio" ? t("libraries.musicTitle") : t("libraries.title")}
        </h1>
        <p className="text-base text-muted-foreground">
          {section === "audio" ? t("libraries.musicDescription") : t("libraries.description")}
        </p>
      </div>

      {libraries.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <FolderOpenIcon />
            </EmptyMedia>
            <EmptyTitle>{t("libraries.emptyTitle")}</EmptyTitle>
            <EmptyDescription>{t("libraries.emptyDescription")}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:gap-5 lg:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          {libraries.map((library) => (
            <LibraryCard key={library.id ?? library.slug} library={library} />
          ))}
        </div>
      )}
    </div>
  );
}
