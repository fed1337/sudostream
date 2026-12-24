import { useEffect } from "react";
import { useTranslation } from "react-i18next";

type RetranslateForm = {
  formState: { errors: object };
  trigger: () => Promise<boolean>;
};

/** Re-run schema validation after a language change so visible errors switch locale. */
export function useRetranslateFormErrors(form: RetranslateForm) {
  const { i18n } = useTranslation();
  const language = i18n.resolvedLanguage ?? i18n.language;

  useEffect(() => {
    if (Object.keys(form.formState.errors).length === 0) {
      return;
    }
    void form.trigger();
  }, [form, language]);
}
