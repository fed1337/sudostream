const foldSpecials: Record<string, string> = {
  ß: "ss",
  æ: "ae",
  œ: "oe",
  ø: "o",
  ł: "l",
  đ: "d",
  þ: "th",
  ё: "е",
  й: "й",
};

type Folded = {
  folded: string;
  map: number[];
};

/** Fold text the same way the server does, keeping a map back to original indexes. */
export function foldSearchText(value: string): Folded {
  const map: number[] = [];
  let folded = "";
  const lower = value.toLowerCase();

  for (let index = 0; index < lower.length; index += 1) {
    const char = lower[index] ?? "";
    const mapped = foldSpecials[char];
    if (mapped) {
      for (const out of mapped) {
        folded += out;
        map.push(index);
      }
      continue;
    }

    for (const part of char.normalize("NFKD")) {
      if (/\p{M}/u.test(part)) {
        continue;
      }
      folded += part;
      map.push(index);
    }
  }

  return { folded, map };
}

export type HighlightPart = {
  text: string;
  hit: boolean;
};

/** Wrap folded query terms inside the original display string. */
export function highlightTerms(text: string, terms: string[]): HighlightPart[] {
  if (!text) {
    return [];
  }
  if (terms.length === 0) {
    return [{ text, hit: false }];
  }

  const { folded, map } = foldSearchText(text);
  const marks = Array.from({ length: text.length }, () => false);
  for (const term of terms) {
    const needle = foldSearchText(term).folded;
    if (!needle) {
      continue;
    }
    let from = 0;
    while (from <= folded.length - needle.length) {
      const at = folded.indexOf(needle, from);
      if (at < 0) {
        break;
      }
      const start = map[at] ?? 0;
      const end = (map[at + needle.length - 1] ?? start) + 1;
      for (let index = start; index < end; index += 1) {
        marks[index] = true;
      }
      from = at + needle.length;
    }
  }

  const parts: HighlightPart[] = [];
  let index = 0;
  while (index < text.length) {
    const hit = marks[index] ?? false;
    let end = index + 1;
    while (end < text.length && (marks[end] ?? false) === hit) {
      end += 1;
    }
    parts.push({ text: text.slice(index, end), hit });
    index = end;
  }

  return parts;
}
