import { getApiSearchSuggest } from "@/client/sdk.gen";
import type { SudoStreamInternalMetadataSearchHit } from "@/client/types.gen";

export async function fetchSearchSuggestions(
  query: string,
): Promise<SudoStreamInternalMetadataSearchHit[]> {
  const response = await getApiSearchSuggest({ query: { q: query } });
  if (response.error || !response.data) {
    throw new Error("search suggest failed");
  }
  return response.data.items ?? [];
}

export function extendedSearchFiltersActive(params: URLSearchParams): boolean {
  return searchFilterKeys.some((key) => params.get(key));
}

export function clearExtendedSearchFilters(params: URLSearchParams) {
  for (const key of searchFilterKeys) {
    params.delete(key);
  }
}

export const searchFilterKeys = [
  "genre",
  "resolution",
  "codec",
  "audioLang",
  "duration",
  "added",
  "person",
  "role",
  "collection",
  "network",
  "studio",
  "country",
  "rating",
  "recordedFrom",
  "recordedTo",
  "device",
  "meta",
  "sizeMin",
  "sizeMax",
  "watch",
  "favorite",
] as const;

export function searchListQuery(params: URLSearchParams, offset: number, limit: number) {
  const list = (key: string) => {
    const values = params.getAll(key);
    return values.length ? values : undefined;
  };
  const text = (key: string) => params.get(key) || undefined;
  const numberOr = (key: string) => {
    const raw = params.get(key);
    if (!raw) {
      return undefined;
    }
    const parsed = Number(raw);
    return Number.isFinite(parsed) ? parsed : undefined;
  };

  return {
    q: (params.get("q") ?? "").trim(),
    limit,
    offset,
    kind: text("kind"),
    sort: text("sort"),
    library: list("library"),
    libraryType: text("libraryType"),
    fileType: list("fileType"),
    yearFrom: numberOr("yearFrom"),
    yearTo: numberOr("yearTo"),
    show: text("show"),
    genre: list("genre"),
    resolution: list("resolution"),
    codec: list("codec"),
    audioLang: list("audioLang"),
    duration: text("duration"),
    added: text("added"),
    person: list("person"),
    role: text("role"),
    collection: list("collection"),
    network: list("network"),
    studio: list("studio"),
    country: list("country"),
    rating: list("rating"),
    recordedFrom: text("recordedFrom"),
    recordedTo: text("recordedTo"),
    device: list("device"),
    meta: list("meta"),
    sizeMin: numberOr("sizeMin"),
    sizeMax: numberOr("sizeMax"),
    watch: text("watch"),
    favorite: params.get("favorite") === "1" ? true : undefined,
  };
}
