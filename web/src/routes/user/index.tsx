import { useTranslation } from "react-i18next";

import { ChangeEmailForm } from "@/components/account/change-email-form";
import { ChangePasswordForm } from "@/components/account/change-password-form";
import { LanguagePreferencesSection } from "@/components/account/language-preferences-section";
import { PlayerFeatureToggles } from "@/components/account/player-feature-toggles";
import { SessionsSection } from "@/components/account/sessions-section";
import { TwoFactorSection } from "@/components/account/two-factor-section";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentUser } from "@/hooks/use-auth";

function profileDisplayName(user?: {
  displayName?: string;
  username?: string;
  email?: string;
}): string {
  const displayName = user?.displayName?.trim();
  if (displayName) {
    return displayName;
  }
  const username = user?.username?.trim();
  if (username) {
    return username;
  }
  const email = user?.email?.trim();
  if (!email) {
    return "—";
  }
  const local = email.split("@")[0]?.trim();
  return local || email;
}

function avatarInitial(user?: { displayName?: string; username?: string; email?: string }): string {
  const label = profileDisplayName(user);
  if (label === "—") {
    return "?";
  }
  return label[0]?.toUpperCase() ?? "?";
}

export default function UserIndexPage() {
  const { t } = useTranslation();
  const { data, isLoading } = useCurrentUser();

  if (isLoading) {
    return (
      <div className="flex flex-col gap-6">
        <Skeleton className="h-8 w-48" />
        <div className="grid gap-6 lg:grid-cols-2">
          <Skeleton className="h-48 w-full rounded-xl" />
          <Skeleton className="h-48 w-full rounded-xl" />
        </div>
      </div>
    );
  }

  const user = data?.user;
  const email = user?.email ?? "";
  const displayName = profileDisplayName(user);
  const username = user?.username?.trim() || "";

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h1 className="text-2xl font-semibold tracking-tight">{t("account.title")}</h1>
        <p className="text-muted-foreground">{t("account.description")}</p>
      </div>

      <div className="grid gap-6 lg:grid-cols-2 lg:items-stretch">
        <Card className="h-full">
          <CardHeader>
            <CardTitle className="text-lg">{t("account.profile")}</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            <div className="flex items-center gap-3">
              <Avatar className="size-12 rounded-lg">
                <AvatarFallback className="rounded-lg text-base">
                  {avatarInitial(user)}
                </AvatarFallback>
              </Avatar>
              <div className="min-w-0">
                <p className="truncate font-medium">{displayName}</p>
                <p className="truncate text-sm text-muted-foreground">{email || "—"}</p>
              </div>
            </div>
            <dl className="flex flex-col gap-3 text-sm">
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">{t("account.displayName")}</dt>
                <dd className="truncate font-medium">{displayName}</dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">{t("account.username")}</dt>
                <dd
                  className={
                    username ? "truncate font-medium" : "truncate font-medium text-muted-foreground"
                  }
                >
                  {username || t("account.usernameUnavailable")}
                </dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">{t("account.email")}</dt>
                <dd className="truncate font-medium">{email || "—"}</dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">{t("account.role")}</dt>
                <dd className="capitalize font-medium">{user?.role ?? "—"}</dd>
              </div>
            </dl>
          </CardContent>
        </Card>

        <PlayerFeatureToggles />
      </div>

      <div className="grid gap-6 lg:grid-cols-2 lg:items-stretch">
        <LanguagePreferencesSection />
        <TwoFactorSection />
      </div>

      <div className="grid gap-6 lg:grid-cols-2 lg:items-stretch">
        <ChangePasswordForm />
        <ChangeEmailForm />
      </div>

      <SessionsSection />
    </div>
  );
}
