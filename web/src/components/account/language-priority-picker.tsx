import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon, ChevronUpIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  audioLanguageLabel,
  languageFlagEmoji,
  type AudioLanguageOption,
} from "@/lib/audio-languages";
import { cn } from "@/lib/utils";

const LIST_HEIGHT_CLASS = "h-64";

type LanguagePriorityPickerProps = {
  catalog: readonly AudioLanguageOption[];
  enabled: string[];
  onChange: (next: string[]) => void;
  disabled?: boolean;
  filterId: string;
  hint: string;
  showRank?: boolean;
};

export function LanguagePriorityPicker({
  catalog,
  enabled,
  onChange,
  disabled,
  filterId,
  hint,
  showRank = true,
}: LanguagePriorityPickerProps) {
  const { t } = useTranslation();
  const [selectedEnabled, setSelectedEnabled] = useState<string[]>([]);
  const [selectedAvailable, setSelectedAvailable] = useState<string[]>([]);
  const [availableFilter, setAvailableFilter] = useState("");

  const enabledSet = useMemo(() => new Set(enabled), [enabled]);

  const availableOptions = useMemo(() => {
    const query = availableFilter.trim().toLowerCase();
    return catalog.filter((option) => {
      if (enabledSet.has(option.code)) {
        return false;
      }
      if (!query) {
        return true;
      }
      return option.code.includes(query) || option.label.toLowerCase().includes(query);
    });
  }, [catalog, enabledSet, availableFilter]);

  const toggleCode = (list: string[], code: string) => {
    if (list.includes(code)) {
      return list.filter((item) => item !== code);
    }
    return [...list, code];
  };

  const moveSelectedToEnabled = () => {
    if (selectedAvailable.length === 0) {
      return;
    }
    const ordered = availableOptions
      .map((option) => option.code)
      .filter((code) => selectedAvailable.includes(code));
    onChange([...enabled, ...ordered.filter((code) => !enabled.includes(code))]);
    setSelectedAvailable([]);
    setSelectedEnabled([]);
  };

  const moveSelectedToAvailable = () => {
    if (selectedEnabled.length === 0) {
      return;
    }
    onChange(enabled.filter((code) => !selectedEnabled.includes(code)));
    setSelectedEnabled([]);
    setSelectedAvailable([]);
  };

  const moveEnabled = (direction: -1 | 1) => {
    if (selectedEnabled.length !== 1) {
      return;
    }
    const code = selectedEnabled[0];
    if (!code) {
      return;
    }
    const index = enabled.indexOf(code);
    const nextIndex = index + direction;
    if (index < 0 || nextIndex < 0 || nextIndex >= enabled.length) {
      return;
    }
    const next = [...enabled];
    const [item] = next.splice(index, 1);
    if (item === undefined) {
      return;
    }
    next.splice(nextIndex, 0, item);
    onChange(next);
  };

  const canMoveUp = selectedEnabled.length === 1 && enabled.indexOf(selectedEnabled[0] ?? "") > 0;
  const canMoveDown =
    selectedEnabled.length === 1 &&
    enabled.indexOf(selectedEnabled[0] ?? "") >= 0 &&
    enabled.indexOf(selectedEnabled[0] ?? "") < enabled.length - 1;

  return (
    <div className="flex flex-col gap-3">
      <FieldDescription>{hint}</FieldDescription>

      <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] md:items-stretch">
        <LanguageRowList
          title={t("account.audioLanguagesEnabled")}
          emptyLabel={t("account.audioLanguagesEnabledEmpty")}
          codes={enabled}
          catalog={catalog}
          selected={selectedEnabled}
          disabled={disabled}
          showRank={showRank}
          onSelect={(code) => {
            setSelectedEnabled((prev) => toggleCode(prev, code));
            setSelectedAvailable([]);
          }}
        />

        <div className="flex flex-row justify-center gap-1 md:flex-col md:justify-center">
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label={t("account.audioLanguagesAdd")}
            disabled={selectedAvailable.length === 0 || disabled}
            onClick={moveSelectedToEnabled}
          >
            <ChevronLeftIcon className="rtl:rotate-180" />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label={t("account.audioLanguagesRemove")}
            disabled={selectedEnabled.length === 0 || disabled}
            onClick={moveSelectedToAvailable}
          >
            <ChevronRightIcon className="rtl:rotate-180" />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label={t("account.audioLanguagesMoveUp")}
            disabled={!canMoveUp || disabled}
            onClick={() => {
              moveEnabled(-1);
            }}
          >
            <ChevronUpIcon />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label={t("account.audioLanguagesMoveDown")}
            disabled={!canMoveDown || disabled}
            onClick={() => {
              moveEnabled(1);
            }}
          >
            <ChevronDownIcon />
          </Button>
        </div>

        <div className="flex min-w-0 flex-col gap-2">
          <Field className="gap-1.5">
            <FieldLabel htmlFor={filterId}>{t("account.audioLanguagesAvailable")}</FieldLabel>
            <Input
              id={filterId}
              value={availableFilter}
              onChange={(event) => {
                setAvailableFilter(event.target.value);
              }}
              placeholder={t("account.audioLanguagesFilterPlaceholder")}
              disabled={disabled}
            />
          </Field>
          <LanguageRowList
            title={null}
            emptyLabel={t("account.audioLanguagesAvailableEmpty")}
            codes={availableOptions.map((option) => option.code)}
            catalog={catalog}
            selected={selectedAvailable}
            disabled={disabled}
            showRank={false}
            onSelect={(code) => {
              setSelectedAvailable((prev) => toggleCode(prev, code));
              setSelectedEnabled([]);
            }}
          />
        </div>
      </div>
    </div>
  );
}

function LanguageRowList({
  title,
  emptyLabel,
  codes,
  catalog,
  selected,
  disabled,
  showRank,
  onSelect,
}: {
  title: string | null;
  emptyLabel: string;
  codes: string[];
  catalog: readonly AudioLanguageOption[];
  selected: string[];
  disabled?: boolean;
  showRank: boolean;
  onSelect: (code: string) => void;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {title ? <FieldLabel>{title}</FieldLabel> : null}
      <div
        className={cn(LIST_HEIGHT_CLASS, "overflow-y-auto rounded-md border bg-background p-2")}
        role="listbox"
        aria-multiselectable="true"
      >
        {codes.length === 0 ? (
          <p className="px-1 py-2 text-sm text-muted-foreground md:text-base">{emptyLabel}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {codes.map((code, index) => {
              const isSelected = selected.includes(code);
              const label = audioLanguageLabel(code, catalog);
              return (
                <li key={code}>
                  <button
                    type="button"
                    role="option"
                    aria-selected={isSelected}
                    disabled={disabled}
                    className={cn(
                      "flex w-full cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted/50 md:text-base",
                      isSelected && "bg-muted",
                      disabled && "pointer-events-none opacity-50",
                    )}
                    onClick={() => {
                      onSelect(code);
                    }}
                  >
                    <span className="shrink-0 text-base leading-none" aria-hidden="true">
                      {languageFlagEmoji(code)}
                    </span>
                    <span className="min-w-0 flex-1 truncate">
                      {showRank ? (
                        <span className="text-muted-foreground tabular-nums">{index + 1}. </span>
                      ) : null}
                      {label}
                      <span className="text-muted-foreground"> ({code})</span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </div>
  );
}
