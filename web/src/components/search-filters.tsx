import { useTranslation } from "react-i18next";

import { searchFilterKeys } from "@/api/search";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

const resolutions = ["sd", "720p", "1080p", "4k"] as const;
const durations = ["lt30", "30-60", "60-120", "gt120"] as const;
const addedWindows = ["7d", "30d", "90d", "1y"] as const;
const watchStates = ["unwatched", "in_progress", "watched"] as const;
const roles = ["cast", "director", "writer", "producer"] as const;
const metaStates = [
  "missing_title",
  "missing_year",
  "missing_episode",
  "identity_conflict",
  "no_ids",
  "edited",
  "nfo",
] as const;
const chipKeys = [
  "genre",
  "codec",
  "audioLang",
  "person",
  "collection",
  "network",
  "studio",
  "country",
  "rating",
  "device",
] as const;

export type StreamFacets = Partial<Record<"hdr" | "subLang", { value: string; count: number }[]>>;

export function SearchFilters({
  facets,
  params,
  replaceParams,
}: {
  facets?: StreamFacets;
  params: URLSearchParams;
  replaceParams: (mutate: (params: URLSearchParams) => void) => void;
}) {
  const { t } = useTranslation();
  const active = searchFilterKeys.filter((key) => params.get(key)).length;

  return (
    <Collapsible>
      <CollapsibleTrigger asChild>
        <Button type="button" variant="outline">
          {t("search.moreFilters")}
          {active ? ` (${active})` : ""}
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="flex flex-col gap-3 pt-3">
        <div className="flex flex-wrap items-end gap-3">
          {chipKeys.map((key) => (
            <ChipField
              key={key}
              param={key}
              label={t(`search.filter.${key}`)}
              params={params}
              replaceParams={replaceParams}
            />
          ))}
          <SelectField
            param="role"
            label={t("search.filter.role")}
            value={params.get("role") ?? ""}
            options={roles.map((value) => ({ value, label: t(`search.role.${value}`) }))}
            replaceParams={replaceParams}
          />
          <SelectField
            param="duration"
            label={t("search.filter.duration")}
            value={params.get("duration") ?? ""}
            options={durations.map((value) => ({
              value,
              label: t(`search.duration.${value}`),
            }))}
            replaceParams={replaceParams}
          />
          <SelectField
            param="added"
            label={t("search.filter.added")}
            value={params.get("added") ?? ""}
            options={addedWindows.map((value) => ({ value, label: t(`search.added.${value}`) }))}
            replaceParams={replaceParams}
          />
          <SelectField
            param="watch"
            label={t("search.filter.watch")}
            value={params.get("watch") ?? ""}
            options={watchStates.map((value) => ({ value, label: t(`search.watch.${value}`) }))}
            replaceParams={replaceParams}
          />
        </div>
        {(["hdr", "subLang"] as const).map((param) => {
          const counts = new Map(facets?.[param]?.map(({ value, count }) => [value, count]));
          const values = new Set([
            ...(param === "hdr" ? ["hdr10", "hlg", "dovi"] : []),
            ...counts.keys(),
            ...params.getAll(param),
          ]);
          return values.size ? (
            <CheckRow
              key={param}
              param={param}
              label={t(`search.filter.${param}`)}
              params={params}
              replaceParams={replaceParams}
              options={[...values].map((value) => ({
                value,
                label: `${param === "hdr" ? ({ hdr10: "HDR10", hlg: "HLG", dovi: "Dolby Vision" }[value] ?? value) : value} (${counts.get(value) ?? 0})`,
                disabled: !counts.get(value) && !params.getAll(param).includes(value),
              }))}
            />
          ) : null;
        })}
        <CheckRow
          param="resolution"
          label={t("search.filter.resolution")}
          options={resolutions.map((value) => ({ value, label: value }))}
          params={params}
          replaceParams={replaceParams}
        />
        <CheckRow
          param="meta"
          label={t("search.filter.meta")}
          options={metaStates.map((value) => ({ value, label: t(`search.meta.${value}`) }))}
          params={params}
          replaceParams={replaceParams}
        />
        <div className="flex flex-wrap items-end gap-3">
          <BlurField
            param="sizeMin"
            label={t("search.filter.sizeMin")}
            params={params}
            replaceParams={replaceParams}
          />
          <BlurField
            param="sizeMax"
            label={t("search.filter.sizeMax")}
            params={params}
            replaceParams={replaceParams}
          />
          <BlurField
            param="recordedFrom"
            label={t("search.filter.recordedFrom")}
            params={params}
            replaceParams={replaceParams}
            type="date"
          />
          <BlurField
            param="recordedTo"
            label={t("search.filter.recordedTo")}
            params={params}
            replaceParams={replaceParams}
            type="date"
          />
          <label className="flex items-center gap-2 text-sm md:text-base">
            <Checkbox
              checked={params.get("favorite") === "1"}
              onCheckedChange={(checked) =>
                replaceParams((next) => {
                  if (checked === true) {
                    next.set("favorite", "1");
                  } else {
                    next.delete("favorite");
                  }
                })
              }
            />
            {t("search.filter.favorite")}
          </label>
        </div>
      </CollapsibleContent>
    </Collapsible>
  );
}

function ChipField({
  param,
  label,
  params,
  replaceParams,
}: {
  param: string;
  label: string;
  params: URLSearchParams;
  replaceParams: (mutate: (params: URLSearchParams) => void) => void;
}) {
  const values = params.getAll(param);
  return (
    <label className="flex min-w-40 flex-col gap-1 text-sm md:text-base">
      {label}
      <Input
        aria-label={label}
        onKeyDown={(event) => {
          if (event.key !== "Enter") {
            return;
          }
          event.preventDefault();
          const value = event.currentTarget.value.trim();
          if (!value || values.includes(value)) {
            return;
          }
          replaceParams((next) => next.append(param, value));
          event.currentTarget.value = "";
        }}
      />
      {values.length ? (
        <span className="flex flex-wrap gap-1">
          {values.map((value) => (
            <Button
              key={value}
              type="button"
              variant="secondary"
              onClick={() =>
                replaceParams((next) => {
                  const kept = next.getAll(param).filter((item) => item !== value);
                  next.delete(param);
                  for (const item of kept) {
                    next.append(param, item);
                  }
                })
              }
            >
              {value}
            </Button>
          ))}
        </span>
      ) : null}
    </label>
  );
}

function SelectField({
  param,
  label,
  value,
  options,
  replaceParams,
}: {
  param: string;
  label: string;
  value: string;
  options: Array<{ value: string; label: string }>;
  replaceParams: (mutate: (params: URLSearchParams) => void) => void;
}) {
  const { t } = useTranslation();
  return (
    <label className="flex flex-col gap-1 text-sm md:text-base">
      {label}
      <Select
        value={value || "__any__"}
        onValueChange={(nextValue) =>
          replaceParams((next) => {
            if (nextValue === "__any__") {
              next.delete(param);
            } else {
              next.set(param, nextValue);
            }
          })
        }
      >
        <SelectTrigger aria-label={label} className="w-full md:w-fit">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            <SelectItem value="__any__">{t("search.any")}</SelectItem>
            {options
              .filter((option) => Boolean(option.value))
              .map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  {option.label}
                </SelectItem>
              ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </label>
  );
}

function CheckRow({
  param,
  label,
  options,
  params,
  replaceParams,
}: {
  param: string;
  label: string;
  options: Array<{ value: string; label: string; disabled?: boolean }>;
  params: URLSearchParams;
  replaceParams: (mutate: (params: URLSearchParams) => void) => void;
}) {
  const selected = new Set(params.getAll(param));
  return (
    <div className="flex flex-wrap items-center gap-3 text-sm md:text-base">
      <span className="text-muted-foreground">{label}</span>
      {options.map((option) => (
        <label key={option.value} className="flex items-center gap-2">
          <Checkbox
            checked={selected.has(option.value)}
            disabled={option.disabled}
            onCheckedChange={() =>
              replaceParams((next) => {
                const values = new Set(next.getAll(param));
                if (values.has(option.value)) {
                  values.delete(option.value);
                } else {
                  values.add(option.value);
                }
                next.delete(param);
                for (const value of values) {
                  next.append(param, value);
                }
              })
            }
          />
          {option.label}
        </label>
      ))}
    </div>
  );
}

function BlurField({
  param,
  label,
  params,
  replaceParams,
  type = "text",
}: {
  param: string;
  label: string;
  params: URLSearchParams;
  replaceParams: (mutate: (params: URLSearchParams) => void) => void;
  type?: string;
}) {
  const current = params.get(param) ?? "";
  return (
    <label className="flex flex-col gap-1 text-sm md:text-base">
      {label}
      <Input
        key={`${param}-${current}`}
        type={type}
        defaultValue={current}
        aria-label={label}
        className="w-full md:w-40"
        onBlur={(event) =>
          replaceParams((next) => {
            const value = event.target.value.trim();
            if (value) {
              next.set(param, value);
            } else {
              next.delete(param);
            }
          })
        }
      />
    </label>
  );
}
