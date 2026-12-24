import type { Library } from "@/api/media";

export type MediaSection = "video" | "audio";

export function sectionForLibraryType(type: string | undefined): MediaSection {
  return type === "music" ? "audio" : "video";
}

export function sectionHomePath(section: MediaSection): string {
  return `/${section}`;
}

export function sectionLibrariesPath(section: MediaSection): string {
  return `/${section}/libraries`;
}

export function libraryBasePath(library: Pick<Library, "slug" | "relPath" | "type">): string {
  const slug = library.slug ?? library.relPath ?? "";
  return `${sectionLibrariesPath(sectionForLibraryType(library.type))}/${slug}`;
}

export function libraryCatalogPath(slug: string): string {
  return `/video/libraries/${slug}`;
}

export function libraryBrowseHref(section: MediaSection, slug: string, subPath?: string): string {
  const base = `${sectionLibrariesPath(section)}/${slug}/browse`;
  return subPath ? `${base}/${subPath}` : base;
}

export function librarySeriesPath(slug: string, showKey: string): string {
  return `/video/libraries/${slug}/series/${encodeURIComponent(showKey)}`;
}
