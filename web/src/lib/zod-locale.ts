import { z } from "zod";
import { en, ru } from "zod/locales";

export function applyZodLocale(language: string | undefined) {
  const base = language?.split("-")[0]?.toLowerCase();
  z.config(base === "ru" ? ru() : en());
}
