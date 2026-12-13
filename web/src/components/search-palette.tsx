import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { SearchIcon } from "lucide-react";

import { fetchSearchSuggestions } from "@/api/search";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useCurrentUser } from "@/hooks/use-auth";
import { searchResultHref } from "@/lib/search-href";
import { cn } from "@/lib/utils";

const suggestDelayMs = 200;
const recentLimit = 8;

function recentStorageKey(userId: string): string {
  return `sudostream.search.recent.${userId}`;
}

function readRecent(userId: string): string[] {
  if (!userId) {
    return [];
  }
  try {
    const raw = localStorage.getItem(recentStorageKey(userId));
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed) ? parsed.filter((item) => typeof item === "string") : [];
  } catch {
    return [];
  }
}

function rememberSearch(userId: string, query: string) {
  const trimmed = query.trim();
  if (!userId || !trimmed) {
    return;
  }
  const next = [trimmed, ...readRecent(userId).filter((item) => item !== trimmed)].slice(
    0,
    recentLimit,
  );
  localStorage.setItem(recentStorageKey(userId), JSON.stringify(next));
}

export function SearchPalette() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const user = useCurrentUser();
  const userId = user.data?.user?.id ?? "";
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [active, setActive] = useState(0);

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(query.trim()), suggestDelayMs);
    return () => window.clearTimeout(timer);
  }, [query]);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target;
      const typing =
        target instanceof HTMLElement &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable);
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setOpen(true);
        return;
      }
      if (event.key === "/" && !typing && !event.metaKey && !event.ctrlKey && !event.altKey) {
        event.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const suggest = useQuery({
    queryKey: ["search-suggest", debounced],
    queryFn: () => fetchSearchSuggestions(debounced),
    enabled: open && debounced.length > 0,
  });
  const hits = suggest.data ?? [];
  const recent = readRecent(userId);
  const rows = debounced ? hits.length : recent.length;

  const goSearch = (value: string) => {
    const trimmed = value.trim();
    if (!trimmed) {
      return;
    }
    rememberSearch(userId, trimmed);
    setOpen(false);
    setQuery("");
    void navigate(`/search?q=${encodeURIComponent(trimmed)}`);
  };

  return (
    <>
      <Button
        type="button"
        variant="outline"
        className="h-10 w-full min-w-0 justify-start px-3 font-normal text-muted-foreground md:h-12"
        onClick={() => setOpen(true)}
      >
        <SearchIcon />
        <span className="truncate">{t("search.placeholder")}</span>
      </Button>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) {
            setQuery("");
            setActive(0);
          }
        }}
      >
        <DialogContent className="gap-3 sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{t("search.title")}</DialogTitle>
          </DialogHeader>
          <Input
            autoFocus
            value={query}
            placeholder={t("search.placeholder")}
            aria-label={t("search.title")}
            onChange={(event) => {
              setQuery(event.target.value);
              setActive(0);
            }}
            onKeyDown={(event) => {
              if (event.key === "ArrowDown") {
                event.preventDefault();
                setActive((current) => (rows === 0 ? 0 : (current + 1) % rows));
              } else if (event.key === "ArrowUp") {
                event.preventDefault();
                setActive((current) => (rows === 0 ? 0 : (current - 1 + rows) % rows));
              } else if (event.key === "Enter") {
                event.preventDefault();
                if (debounced && hits[active]) {
                  rememberSearch(userId, debounced);
                  setOpen(false);
                  setQuery("");
                  void navigate(searchResultHref(hits[active]));
                  return;
                }
                if (!debounced && recent[active]) {
                  goSearch(recent[active]);
                  return;
                }
                goSearch(query);
              }
            }}
          />
          <ul className="flex max-h-80 flex-col gap-1 overflow-auto">
            {debounced
              ? hits.map((item, index) => (
                  <li key={`${item.kind}-${item.path}-${item.showKey}`}>
                    <button
                      type="button"
                      className={cn(
                        "flex w-full flex-col rounded-md px-3 py-2 text-left text-sm md:text-base",
                        index === active ? "bg-muted" : "hover:bg-muted/60",
                      )}
                      onMouseEnter={() => setActive(index)}
                      onClick={() => {
                        rememberSearch(userId, debounced);
                        setOpen(false);
                        setQuery("");
                        void navigate(searchResultHref(item));
                      }}
                    >
                      <span>{item.title ?? item.path}</span>
                      <span className="text-muted-foreground">
                        {item.librarySlug}
                        {item.year ? ` · ${item.year}` : ""}
                      </span>
                    </button>
                  </li>
                ))
              : recent.map((value, index) => (
                  <li key={value}>
                    <button
                      type="button"
                      className={cn(
                        "w-full rounded-md px-3 py-2 text-left text-sm md:text-base",
                        index === active ? "bg-muted" : "hover:bg-muted/60",
                      )}
                      onMouseEnter={() => setActive(index)}
                      onClick={() => goSearch(value)}
                    >
                      {value}
                    </button>
                  </li>
                ))}
          </ul>
          {debounced && !suggest.isLoading && hits.length === 0 ? (
            <p className="text-sm text-muted-foreground md:text-base">{t("search.noResults")}</p>
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  );
}
