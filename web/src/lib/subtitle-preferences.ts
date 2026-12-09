export const SUBTITLE_MODES = ["off", "forceOff", "prefer"] as const;

export type SubtitleMode = (typeof SUBTITLE_MODES)[number];

export type SubtitlePreferenceDecision =
  | { action: "force-off" }
  | { action: "leave-default" }
  | { action: "select"; language: string };

export function isSubtitleMode(value: string | null | undefined): value is SubtitleMode {
  return value === "off" || value === "forceOff" || value === "prefer";
}

export function normalizeSubtitleMode(value: string | null | undefined): SubtitleMode {
  return isSubtitleMode(value) ? value : "off";
}

/** Primary BCP-47 / ISO language subtag (lowercase). */
export function primaryLanguageTag(raw: string | null | undefined): string {
  if (!raw) {
    return "";
  }
  const trimmed = raw.trim().toLowerCase();
  if (!trimmed) {
    return "";
  }
  return trimmed.split(/[-_]/)[0] ?? trimmed;
}

export function languageTagsMatch(trackLanguage: string, preferred: string): boolean {
  const track = primaryLanguageTag(trackLanguage);
  const want = primaryLanguageTag(preferred);
  if (!track || !want) {
    return false;
  }
  if (track === want) {
    return true;
  }
  // Common 2↔3 letter aliases used by media containers / ffprobe.
  const aliases: Record<string, string> = {
    eng: "en",
    fre: "fr",
    fra: "fr",
    ger: "de",
    deu: "de",
    spa: "es",
    ita: "it",
    por: "pt",
    rus: "ru",
    jpn: "ja",
    chi: "zh",
    zho: "zh",
    kor: "ko",
    und: "",
  };
  const trackNorm = aliases[track] ?? track;
  const wantNorm = aliases[want] ?? want;
  return Boolean(trackNorm && wantNorm && trackNorm === wantNorm);
}

/**
 * Decide how the player should treat subtitle/caption tracks.
 * - off → leave file / container default alone
 * - forceOff → hide all captions
 * - prefer → select first matching preferred language; else leave file default
 */
export function resolveSubtitlePreference(options: {
  mode: SubtitleMode;
  preferredLanguages: readonly string[];
  trackLanguages: readonly string[];
}): SubtitlePreferenceDecision {
  if (options.mode === "off") {
    return { action: "leave-default" };
  }
  if (options.mode === "forceOff") {
    return { action: "force-off" };
  }

  for (const preferred of options.preferredLanguages) {
    const match = options.trackLanguages.find((trackLang) =>
      languageTagsMatch(trackLang, preferred),
    );
    if (match !== undefined) {
      return { action: "select", language: preferred };
    }
  }

  return { action: "leave-default" };
}

export function isSubtitleKind(kind: string | null | undefined): boolean {
  const normalized = (kind ?? "").toLowerCase();
  return normalized === "subtitles" || normalized === "captions";
}

/** Apply a preference decision to a live TextTrackList (mutates track.mode). */
export function applySubtitlePreferenceToTracks(
  tracks: TextTrackList,
  decision: SubtitlePreferenceDecision,
): void {
  if (decision.action === "leave-default") {
    return;
  }

  for (let index = 0; index < tracks.length; index += 1) {
    const track = tracks[index];
    if (!track || !isSubtitleKind(track.kind)) {
      continue;
    }
    if (decision.action === "force-off") {
      track.mode = "disabled";
      continue;
    }
    track.mode = languageTagsMatch(track.language, decision.language) ? "showing" : "disabled";
  }
}
