import type { SudoStreamInternalMetadataSearchHit } from "@/client/types.gen";
import { playerPath } from "@/lib/media-urls";

export function searchResultHref(item: SudoStreamInternalMetadataSearchHit): string {
  const path = item.path ?? "";
  if (item.kind === "series" && item.librarySlug && item.showKey) {
    return `/libraries/${item.librarySlug}/series/${item.showKey}`;
  }
  if (path && (item.kind === "film" || item.kind === "episode" || item.kind === "file")) {
    return playerPath(path, "/search");
  }
  if (item.libraryType === "film" && path) {
    return playerPath(path, "/search");
  }
  if (item.librarySlug && path) {
    return `/libraries/${item.librarySlug}/browse/${path}`;
  }
  return path ? playerPath(path, "/search") : "/libraries";
}
