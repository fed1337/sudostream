import { Link, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { SearchIcon } from "lucide-react";
import { useQuery } from "@tanstack/react-query";

import { getApiSearchOptions } from "@/client/@tanstack/react-query.gen";
import type { GetApiSearchData } from "@/client/types.gen";
import {
  clearExtendedSearchFilters,
  extendedSearchFiltersActive,
  searchListQuery,
} from "@/api/search";
import { ListPager } from "@/components/list-pager";
import { SearchFilters } from "@/components/search-filters";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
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
import { formatDuration } from "@/lib/media-item";
import { MEDIA_PAGE_SIZE, pageToOffset, parsePageParam } from "@/lib/pagination";
import { highlightTerms } from "@/lib/search-highlight";
import { searchResultHref } from "@/lib/search-href";

const kindOrder = ["all", "series", "episode", "film", "file"] as const;

function episodeCode(season?: number, episode?: number): string {
  if (!season && !episode) {
    return "";
  }
  return `S${String(season ?? 0).padStart(2, "0")}E${String(episode ?? 0).padStart(2, "0")}`;
}

function Highlighted({ text, terms }: { text: string; terms?: string[] }) {
  const parts = highlightTerms(text, terms ?? []);
  return (
    <>
      {parts.map((part, index) =>
        part.hit ? (
          <mark key={`${part.text}-${index}`} className="search-hit">
            {part.text}
          </mark>
        ) : (
          <span key={`${part.text}-${index}`}>{part.text}</span>
        ),
      )}
    </>
  );
}

export default function SearchPage() {
  const { t } = useTranslation();
  const [searchParams, setSearchParams] = useSearchParams();
  const query = (searchParams.get("q") ?? "").trim();
  const page = parsePageParam(searchParams.get("page"));
  const kind = searchParams.get("kind") ?? "";
  const sort = searchParams.get("sort") ?? "";
  const libraryType = searchParams.get("libraryType") ?? "";
  const show = searchParams.get("show") ?? "";
  const yearFrom = searchParams.get("yearFrom") ?? "";
  const yearTo = searchParams.get("yearTo") ?? "";
  const libraries = searchParams.getAll("library");
  const fileTypes = searchParams.getAll("fileType");

  const searchQuery = useQuery({
    ...getApiSearchOptions({
      query: searchListQuery(
        searchParams,
        pageToOffset(page),
        MEDIA_PAGE_SIZE,
      ) as GetApiSearchData["query"],
    }),
    enabled: Boolean(query),
  });

  const replaceParams = (mutate: (params: URLSearchParams) => void) => {
    const params = new URLSearchParams(searchParams);
    mutate(params);
    params.delete("page");
    setSearchParams(params, { replace: true });
  };

  const setPage = (next: number) => {
    const params = new URLSearchParams(searchParams);
    if (next <= 1) {
      params.delete("page");
    } else {
      params.set("page", String(next));
    }
    setSearchParams(params, { replace: true });
  };

  if (!query) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <SearchIcon />
          </EmptyMedia>
          <EmptyTitle>{t("search.title")}</EmptyTitle>
          <EmptyDescription>{t("search.emptyQuery")}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }

  if (searchQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-48 w-full rounded-xl" />
      </div>
    );
  }

  if (searchQuery.isError) {
    return (
      <Alert variant="destructive">
        <AlertTitle>{t("search.failed")}</AlertTitle>
        <AlertDescription>{t("common.error")}</AlertDescription>
      </Alert>
    );
  }

  const items = searchQuery.data?.items ?? [];
  const total = searchQuery.data?.total ?? items.length;
  const facets = searchQuery.data?.facets;
  const suggestion = searchQuery.data?.suggestion;
  const kindLabel = (value: string) => {
    switch (value) {
      case "series":
        return t("search.kindSeries");
      case "episode":
        return t("search.kindEpisode");
      case "film":
        return t("search.kindFilm");
      case "file":
        return t("search.kindFile");
      default:
        return t("search.kindAll");
    }
  };
  const fieldLabel = (value?: string) => {
    switch (value) {
      case "episodeTitle":
        return t("search.matchEpisodeTitle");
      case "description":
        return t("search.matchDescription");
      case "filename":
        return t("search.matchFilename");
      default:
        return t("search.matchTitle");
    }
  };
  const kindCounts = new Map((facets?.kind ?? []).map((entry) => [entry.value, entry.count ?? 0]));
  const filtersActive = Boolean(
    kind ||
    sort ||
    libraryType ||
    show ||
    yearFrom ||
    yearTo ||
    libraries.length ||
    fileTypes.length ||
    extendedSearchFiltersActive(searchParams),
  );

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold tracking-tight">{t("search.title")}</h1>
        <p className="text-muted-foreground">{t("search.resultsFor", { query, count: total })}</p>
      </div>

      <div className="flex flex-wrap gap-2">
        {kindOrder
          .filter((value) => (value === "all" ? kindCounts.size > 0 : kindCounts.has(value)))
          .map((value) => (
            <Button
              key={value}
              type="button"
              variant={
                !kind && value === "all" ? "secondary" : kind === value ? "secondary" : "outline"
              }
              onClick={() =>
                replaceParams((params) => {
                  if (value === "all") {
                    params.delete("kind");
                  } else {
                    params.set("kind", value);
                  }
                })
              }
            >
              {kindLabel(value)}
              {kindCounts.get(value) != null ? ` ${kindCounts.get(value)}` : ""}
            </Button>
          ))}
      </div>

      <div className="flex flex-wrap items-end gap-3">
        <label className="flex flex-col gap-1 text-sm md:text-base">
          {t("search.sort")}
          <Select
            value={sort || "relevance"}
            onValueChange={(value) =>
              replaceParams((params) => {
                if (value === "relevance") {
                  params.delete("sort");
                } else {
                  params.set("sort", value);
                }
              })
            }
          >
            <SelectTrigger className="w-full md:w-fit">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value="relevance">{t("search.sortRelevance")}</SelectItem>
                <SelectItem value="title">{t("search.sortTitle")}</SelectItem>
                <SelectItem value="year">{t("search.sortYear")}</SelectItem>
                <SelectItem value="added">{t("search.sortAdded")}</SelectItem>
                <SelectItem value="duration">{t("search.sortDuration")}</SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </label>
        <label className="flex flex-col gap-1 text-sm md:text-base">
          {t("search.libraryType")}
          <Select
            value={libraryType || "__any__"}
            onValueChange={(value) =>
              replaceParams((params) => {
                if (value === "__any__") {
                  params.delete("libraryType");
                } else {
                  params.set("libraryType", value);
                }
              })
            }
          >
            <SelectTrigger className="w-full md:w-fit">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value="__any__">{t("search.any")}</SelectItem>
                {(facets?.libraryType ?? [])
                  .filter((entry) => Boolean(entry.value))
                  .map((entry) => (
                    <SelectItem key={entry.value} value={entry.value ?? ""}>
                      {t(`library.types.${entry.value ?? "film"}`, { defaultValue: entry.value })} (
                      {entry.count})
                    </SelectItem>
                  ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </label>
        <label className="flex flex-col gap-1 text-sm md:text-base">
          {t("search.yearFrom")}
          <Input
            key={`from-${yearFrom}`}
            defaultValue={yearFrom}
            inputMode="numeric"
            className="w-28 md:w-32"
            aria-label={t("search.yearFrom")}
            onBlur={(event) =>
              replaceParams((params) => {
                const value = event.target.value.trim();
                if (value) {
                  params.set("yearFrom", value);
                } else {
                  params.delete("yearFrom");
                }
              })
            }
          />
        </label>
        <label className="flex flex-col gap-1 text-sm md:text-base">
          {t("search.yearTo")}
          <Input
            key={`to-${yearTo}`}
            defaultValue={yearTo}
            inputMode="numeric"
            className="w-28 md:w-32"
            aria-label={t("search.yearTo")}
            onBlur={(event) =>
              replaceParams((params) => {
                const value = event.target.value.trim();
                if (value) {
                  params.set("yearTo", value);
                } else {
                  params.delete("yearTo");
                }
              })
            }
          />
        </label>
        {filtersActive ? (
          <Button
            type="button"
            variant="ghost"
            onClick={() =>
              replaceParams((params) => {
                for (const key of [
                  "kind",
                  "sort",
                  "libraryType",
                  "show",
                  "yearFrom",
                  "yearTo",
                  "library",
                  "fileType",
                ]) {
                  params.delete(key);
                }
                clearExtendedSearchFilters(params);
              })
            }
          >
            {t("search.clearFilters")}
          </Button>
        ) : null}
      </div>

      <SearchFilters
        facets={facets as import("@/components/search-filters").StreamFacets | undefined}
        params={searchParams}
        replaceParams={replaceParams}
      />

      {(facets?.library ?? []).length > 0 ? (
        <div className="flex flex-wrap items-center gap-3 text-sm md:text-base">
          <span className="text-muted-foreground">{t("search.library")}</span>
          {(facets?.library ?? []).map((entry) => {
            const value = entry.value ?? "";
            const checked = libraries.includes(value);
            return (
              <label key={value} className="flex items-center gap-2">
                <Checkbox
                  checked={checked}
                  onCheckedChange={() =>
                    replaceParams((params) => {
                      const next = new Set(params.getAll("library"));
                      if (next.has(value)) {
                        next.delete(value);
                      } else {
                        next.add(value);
                      }
                      params.delete("library");
                      for (const slug of next) {
                        params.append("library", slug);
                      }
                    })
                  }
                />
                {value} ({entry.count})
              </label>
            );
          })}
        </div>
      ) : null}

      {(facets?.fileType ?? []).length > 0 ? (
        <div className="flex flex-wrap items-center gap-3 text-sm md:text-base">
          <span className="text-muted-foreground">{t("search.fileType")}</span>
          {(facets?.fileType ?? []).map((entry) => {
            const value = entry.value ?? "";
            return (
              <label key={value} className="flex items-center gap-2">
                <Checkbox
                  checked={fileTypes.includes(value)}
                  onCheckedChange={() =>
                    replaceParams((params) => {
                      const next = new Set(params.getAll("fileType"));
                      if (next.has(value)) {
                        next.delete(value);
                      } else {
                        next.add(value);
                      }
                      params.delete("fileType");
                      for (const fileType of next) {
                        params.append("fileType", fileType);
                      }
                    })
                  }
                />
                {value} ({entry.count})
              </label>
            );
          })}
        </div>
      ) : null}

      {show ? (
        <Button
          type="button"
          variant="outline"
          onClick={() => replaceParams((params) => params.delete("show"))}
        >
          {t("search.clearShow")}
        </Button>
      ) : null}

      {items.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <SearchIcon />
            </EmptyMedia>
            <EmptyTitle>{t("search.noResults")}</EmptyTitle>
            <EmptyDescription>
              {suggestion
                ? t("search.didYouMean", { suggestion })
                : t("search.noResultsDescription")}
            </EmptyDescription>
            {suggestion ? (
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  replaceParams((params) => {
                    params.set("q", suggestion);
                  })
                }
              >
                {suggestion}
              </Button>
            ) : null}
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          <ul className="flex flex-col gap-2">
            {items.map((item) => {
              const code = episodeCode(item.season, item.episode);
              return (
                <li key={`${item.librarySlug}-${item.kind}-${item.path}-${item.showKey}`}>
                  <div className="flex gap-3 rounded-lg border px-4 py-3">
                    {item.posterUrl ? (
                      <img
                        src={item.posterUrl}
                        alt=""
                        className="size-14 shrink-0 rounded object-cover"
                        onError={(event) => {
                          event.currentTarget.style.display = "none";
                        }}
                      />
                    ) : null}
                    <div className="flex min-w-0 flex-1 flex-col gap-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge variant="outline">{kindLabel(item.kind ?? "file")}</Badge>
                        {item.watched ? (
                          <Badge variant="secondary">{t("search.watched")}</Badge>
                        ) : null}
                        <Link to={searchResultHref(item)} className="font-medium hover:underline">
                          <Highlighted
                            text={item.title ?? item.path ?? ""}
                            terms={item.matchedTerms}
                          />
                        </Link>
                      </div>
                      <p className="text-sm text-muted-foreground md:text-base">
                        {item.librarySlug}
                        {item.year ? ` · ${item.year}` : ""}
                        {code ? ` · ${code}` : ""}
                        {item.durationSeconds ? ` · ${formatDuration(item.durationSeconds)}` : ""}
                        {item.matchField ? ` · ${fieldLabel(item.matchField)}` : ""}
                      </p>
                      {item.snippet ? (
                        <p className="line-clamp-2 text-sm md:text-base">
                          <Highlighted text={item.snippet} terms={item.matchedTerms} />
                        </p>
                      ) : null}
                      {item.kind === "series" && item.showKey ? (
                        <button
                          type="button"
                          className="w-fit text-sm text-primary hover:underline md:text-base"
                          onClick={() =>
                            replaceParams((params) => {
                              params.set("show", item.showKey ?? "");
                              params.delete("kind");
                            })
                          }
                        >
                          {t("search.matchingEpisodes", { count: item.matchCount ?? 0 })}
                        </button>
                      ) : null}
                    </div>
                    <Button
                      type="button"
                      variant="ghost"
                      onClick={() =>
                        setSearchParams(
                          (prev) => {
                            const next = new URLSearchParams(prev);
                            if (item.path) {
                              next.set("meta", item.path);
                            }
                            return next;
                          },
                          { replace: true },
                        )
                      }
                    >
                      {t("browse.info")}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
          <ListPager page={page} total={total} pageSize={MEDIA_PAGE_SIZE} onPageChange={setPage} />
        </>
      )}
    </div>
  );
}
