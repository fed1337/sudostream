import { useTranslation } from "react-i18next";
import { KeyboardIcon, XIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

type Chord = string[];

type ShortcutRow = {
  label: string;
  chords: Chord[];
};

type ShortcutGroup = {
  title: string;
  hint?: string;
  rows: ShortcutRow[];
};

function modifierKey(): string {
  if (typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.userAgent)) {
    return "⌘";
  }
  return "Ctrl";
}

function KeyChord({ keys }: { keys: Chord }) {
  return (
    <span className="inline-flex items-center gap-1">
      {keys.map((key, index) => (
        <span key={`${key}-${index}`} className="inline-flex items-center gap-1">
          {index > 0 ? <span className="text-muted-foreground">+</span> : null}
          <kbd className="inline-flex h-8 min-w-8 items-center justify-center rounded-md border bg-muted px-2 font-sans text-base font-medium text-foreground">
            {key}
          </kbd>
        </span>
      ))}
    </span>
  );
}

function ShortcutList({ rows }: { rows: ShortcutRow[] }) {
  return (
    <ul className="flex flex-col gap-2">
      {rows.map((row) => (
        <li key={row.label} className="flex items-center justify-between gap-8 whitespace-nowrap">
          <span>{row.label}</span>
          <span className="flex shrink-0 items-center gap-2">
            {row.chords.map((chord, index) => (
              <span key={chord.join("+")} className="inline-flex items-center gap-2">
                {index > 0 ? <span className="text-muted-foreground">/</span> : null}
                <KeyChord keys={chord} />
              </span>
            ))}
          </span>
        </li>
      ))}
    </ul>
  );
}

export function ShortcutsDialog() {
  const { t } = useTranslation();
  const mod = modifierKey();

  const groups: ShortcutGroup[] = [
    {
      title: t("shortcuts.files"),
      hint: t("shortcuts.filesHint"),
      rows: [
        { label: t("shortcuts.move"), chords: [["↑"], ["↓"]] },
        {
          label: t("shortcuts.extend"),
          chords: [
            ["Shift", "↑"],
            ["Shift", "↓"],
          ],
        },
        { label: t("shortcuts.openItem"), chords: [["Enter"]] },
        { label: t("shortcuts.info"), chords: [["Space"]] },
        { label: t("shortcuts.parent"), chords: [["Backspace"], ["Alt", "↑"]] },
        { label: t("shortcuts.delete"), chords: [["Delete"]] },
        { label: t("shortcuts.selectPage"), chords: [[mod, "A"]] },
        { label: t("shortcuts.jump"), chords: [["A…"]] },
      ],
    },
    {
      title: t("shortcuts.player"),
      rows: [{ label: t("shortcuts.skipIntro"), chords: [["S"]] }],
    },
    {
      title: t("shortcuts.metadata"),
      rows: [{ label: t("shortcuts.save"), chords: [[mod, "S"]] }],
    },
    {
      title: t("shortcuts.app"),
      rows: [{ label: t("shortcuts.sidebar"), chords: [[mod, "B"]] }],
    },
  ];

  return (
    <Dialog>
      <Tooltip>
        <TooltipTrigger asChild>
          <DialogTrigger asChild>
            <Button variant="ghost" size="icon" aria-label={t("shortcuts.open")}>
              <KeyboardIcon />
            </Button>
          </DialogTrigger>
        </TooltipTrigger>
        <TooltipContent sideOffset={6}>{t("shortcuts.open")}</TooltipContent>
      </Tooltip>
      <DialogContent showCloseButton={false} className="w-max text-base sm:max-w-[calc(100%-2rem)]">
        <DialogHeader className="flex-row items-start justify-between gap-6 pr-0">
          <div className="flex flex-col gap-2">
            <DialogTitle className="text-lg">{t("shortcuts.title")}</DialogTitle>
            <DialogDescription className="text-base">
              {t("shortcuts.description")}
            </DialogDescription>
          </div>
          <DialogClose asChild>
            <Button
              variant="ghost"
              size="icon"
              className="shrink-0"
              aria-label={t("shortcuts.close")}
            >
              <XIcon />
            </Button>
          </DialogClose>
        </DialogHeader>
        <div className="flex flex-col gap-5">
          {groups.map((group) => (
            <section key={group.title} className="flex flex-col gap-2">
              <h3 className="font-medium">{group.title}</h3>
              {group.hint ? (
                <p className="w-0 min-w-full text-muted-foreground">{group.hint}</p>
              ) : null}
              <ShortcutList rows={group.rows} />
            </section>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}
