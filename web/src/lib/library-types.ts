import type { Library, LibraryType } from "@/api/media";
import { libraryBasePath, libraryBrowseHref, sectionForLibraryType } from "@/lib/media-section";

export const LIBRARY_TYPES: LibraryType[] = ["film", "series", "music"];

export function isLibraryType(value: string | undefined): value is LibraryType {
  return value === "film" || value === "series" || value === "music";
}

export function libraryTypeLabelKey(type: LibraryType): string {
  return `library.types.${type}`;
}

export function libraryEntryPath(library: Library): string {
  if (library.type === "film" || library.type === "series") {
    return libraryBasePath(library);
  }

  const slug = library.slug ?? library.relPath ?? "";
  return libraryBrowseHref(sectionForLibraryType(library.type), slug);
}
