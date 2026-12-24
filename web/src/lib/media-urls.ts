import { getAccessToken } from "@/lib/auth-storage";

const host = import.meta.env.VITE_HOST ?? "";

export function absoluteApiUrl(path: string): string {
  if (path.startsWith("http://") || path.startsWith("https://")) {
    return path;
  }

  return `${host}${path}`;
}

const playGrantPattern =
  /\/api\/(?:play|stream)\/g\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(?:\/|$|\?)/i;

/** True when the URL is an unauthenticated play grant (`/api/play|stream/g/{id}`). */
export function isPlayGrantUrl(url: string): boolean {
  return playGrantPattern.test(url);
}

/**
 * Appends the current access token as a query param. Used for routes that still
 * require a JWT and cannot send Authorization (subtitle tracks, legacy media paths).
 * Play-grant URLs already carry the credential in the path.
 */
export function withAccessToken(url: string): string {
  const token = getAccessToken();
  if (!token) {
    return url;
  }

  const separator = url.includes("?") ? "&" : "?";
  return `${url}${separator}access_token=${encodeURIComponent(token)}`;
}

export function authenticatedMediaUrl(apiPath: string): string {
  return withAccessToken(absoluteApiUrl(apiPath));
}

/** URL a device can GET with no Authorization header. */
export function castMediaUrl(url: string): string {
  if (isPlayGrantUrl(url)) {
    return url;
  }

  return withAccessToken(url);
}

export function encodeMediaPath(relPath: string): string {
  return relPath
    .replace(/^\/+/, "")
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/");
}

const VIDEO_EXTENSIONS = new Set([
  ".mp4",
  ".mkv",
  ".webm",
  ".avi",
  ".mov",
  ".m4v",
  ".wmv",
  ".mpg",
  ".mpeg",
]);

export function isVideoFilename(name: string): boolean {
  const dot = name.lastIndexOf(".");
  if (dot < 0) {
    return false;
  }

  return VIDEO_EXTENSIONS.has(name.slice(dot).toLowerCase());
}

const AUDIO_EXTENSIONS = new Set([
  ".mp3",
  ".flac",
  ".aac",
  ".ogg",
  ".wav",
  ".m4a",
  ".opus",
  ".wma",
  ".aiff",
  ".aif",
  ".aifc",
  ".oga",
  ".spx",
  ".m4b",
  ".mp2",
  ".mka",
  ".ape",
  ".wv",
  ".tak",
  ".tta",
  ".mpc",
  ".dsf",
  ".dff",
]);

export function isAudioFilename(name: string): boolean {
  const dot = name.lastIndexOf(".");
  if (dot < 0) {
    return false;
  }

  return AUDIO_EXTENSIONS.has(name.slice(dot).toLowerCase());
}

export function isAudioMediaPath(mediaPath: string): boolean {
  const fileName = mediaPath.replace(/^\/+/, "").split("/").pop() ?? mediaPath;
  return isAudioFilename(fileName);
}

export function isVideoMime(mimeType: string | null | undefined): boolean {
  return mimeType?.startsWith("video/") ?? false;
}

export function canStreamMedia(options: { name: string; mimeType?: string | null }): boolean {
  return isVideoMime(options.mimeType) || isVideoFilename(options.name);
}

export function mediaActionsForPath(
  relPath: string,
  options?: { mimeType?: string | null; name?: string },
): {
  play?: string;
  thumbnail?: string;
  download: string;
  name: string;
  canDelete?: boolean;
} {
  const trimmed = relPath.replace(/^\/+/, "");
  const encoded = encodeMediaPath(trimmed);
  const fileName = trimmed.split("/").pop() ?? trimmed;
  // Display/download name may be a metadata title without an extension; streamability
  // and thumbnails must use the real path basename.
  const name = options?.name ?? fileName;
  const streamable = canStreamMedia({ name: fileName, mimeType: options?.mimeType });
  const hasThumbnail = streamable || options?.mimeType?.startsWith("image/");

  return {
    name,
    download: `/api/download/${encoded}`,
    play: streamable ? `/api/play/${encoded}/master.m3u8` : undefined,
    thumbnail: hasThumbnail ? `/api/thumbnail/${encoded}` : undefined,
  };
}

export function playerPath(
  mediaPath: string,
  returnTo: string,
  options?: { mimeType?: string | null; name?: string },
): string {
  const trimmed = mediaPath.replace(/^\/+/, "");
  const params = new URLSearchParams({ return: returnTo });
  const name = options?.name ?? trimmed.split("/").pop() ?? trimmed;
  if (options?.mimeType) {
    params.set("mime", options.mimeType);
  }
  params.set("title", name);
  return `/play/${trimmed}?${params.toString()}`;
}
