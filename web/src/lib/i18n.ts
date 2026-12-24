import i18n from "i18next";
import LanguageDetector from "i18next-browser-languagedetector";
import { initReactI18next } from "react-i18next";

import en from "@/locales/en/translation.json";
import ru from "@/locales/ru/translation.json";
import { applyZodLocale } from "@/lib/zod-locale";

export const SUPPORTED_LOCALES = [
  { code: "en" as const, flag: "🇬🇧", label: "English" },
  { code: "ru" as const, flag: "🇷🇺", label: "Русский" },
];

export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number]["code"];

export function localeCode(language: string | undefined): SupportedLocale {
  const base = language?.split("-")[0]?.toLowerCase();
  if (base === "ru") {
    return "ru";
  }

  return "en";
}

applyZodLocale(
  typeof localStorage === "undefined"
    ? "en"
    : (localStorage.getItem("i18nextLng") ?? globalThis.navigator?.language),
);

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: {
      en: { translation: en },
      ru: { translation: ru },
    },
    supportedLngs: ["en", "ru"],
    fallbackLng: "en",
    defaultNS: "translation",
    detection: {
      order: ["localStorage", "navigator"],
      caches: ["localStorage"],
    },
    interpolation: {
      escapeValue: false,
    },
  })
  .then(() => {
    applyZodLocale(i18n.resolvedLanguage ?? i18n.language);
  });

i18n.on("languageChanged", (language) => {
  applyZodLocale(language);
});

export default i18n;
