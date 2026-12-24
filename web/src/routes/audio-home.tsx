import { useTranslation } from "react-i18next";
import { MusicIcon } from "lucide-react";

import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";

export default function AudioHomePage() {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-4 md:gap-6">
      <div className="flex flex-col gap-1.5 md:gap-2">
        <h1 className="text-3xl font-semibold tracking-tight">{t("audioHome.title")}</h1>
        <p className="text-base text-muted-foreground">{t("audioHome.description")}</p>
      </div>
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <MusicIcon />
          </EmptyMedia>
          <EmptyTitle>{t("home.comingSoon")}</EmptyTitle>
          <EmptyDescription>{t("audioHome.emptyDescription")}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    </div>
  );
}
