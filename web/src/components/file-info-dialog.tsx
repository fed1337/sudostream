import { useTranslation } from "react-i18next";

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

type FileInfoDialogProps = {
  open: boolean;
  path?: string;
  name?: string;
  onOpenChange: (open: boolean) => void;
};

/** Placeholder until the metadata dialog can view and edit fields. */
export function FileInfoDialog({ open, path, name, onOpenChange }: FileInfoDialogProps) {
  const { t } = useTranslation();

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("browse.metadata")}</DialogTitle>
          <DialogDescription>{name || path}</DialogDescription>
        </DialogHeader>
        <p>{t("browse.metadataStub")}</p>
        {path ? <p className="text-sm break-all text-muted-foreground">{path}</p> : null}
      </DialogContent>
    </Dialog>
  );
}
