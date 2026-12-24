import { useTranslation } from "react-i18next";
import { HardDriveIcon } from "lucide-react";

import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";

export default function RootPage() {
  const { t } = useTranslation();

  return (
    <Empty className="border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <HardDriveIcon />
        </EmptyMedia>
        <EmptyTitle>{t("home.comingSoon")}</EmptyTitle>
        <EmptyDescription>{t("root.emptyDescription")}</EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
