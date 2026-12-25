import type { SudoStreamInternalMetadataSearchHit } from "@/client/types.gen";
import { libraryBrowseHref, librarySeriesPath, sectionForLibraryType } from "@/lib/media-section";
import { playerPath } from "@/lib/media-urls";

export function searchResultHref(item: SudoStreamInternalMetadataSearchHit): string {
  const path = item.path ?? "";
  if (item.kind === "series" && item.librarySlug && item.showKey) {
    return librarySeriesPath(item.librarySlug, item.showKey);
  }
  if (path && (item.kind === "film" || item.kind === "episode" || item.kind === "file")) {
    return playerPath(path, "/search");
  }
  if (item.libraryType === "film" && path) {
    return playerPath(path, "/search");
  }
  if (item.librarySlug && path) {
    return libraryBrowseHref(sectionForLibraryType(item.libraryType), item.librarySlug, path);
  }
  return path ? playerPath(path, "/search") : "/video/libraries";
}
