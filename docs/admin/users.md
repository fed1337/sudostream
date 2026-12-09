# Users

Accounts, roles, library grants, and sessions.

## Roles

| Role | Web UI | Typical use |
|------|--------|-------------|
| **admin** | Full | Settings, users, libraries, trash, schedule |
| **user** | Yes | Browse / watch / download where granted |
| **tv** | **No** | DLNA principal only — holds library grants, cannot sign in |

Login is gated on `users.enabled`. When **email confirmation required** is on, new accounts start disabled until 
confirm (or admin **Enable**).

## Create & invite

| Path | When |
|------|------|
| **Admin → Users → Invite** | SMTP configured — email with accept link |
| **Admin → Users → Create** | No mail / local-only — set a temporary password (must change on first login) |

## Library grants (ACL)

**Admin → Users → (user) → Libraries**

Non-admins need explicit flags per library. Admins bypass all media ACL.

| Flag | Typical use |
|------|-------------|
| `read` | Browse, search, play, download |
| `create` | Writes where the product allows |
| `update` | Metadata edits and similar |
| `delete` | Soft-delete to trash |

!!! tip "TV devices"
    Create a **TV** user, grant `read` on libraries to publish, then select that user under **Admin → Settings → DLNA**.

## Security settings

**Admin → Settings → Authentication**

| Setting | Effect |
|---------|--------|
| Email confirmation required | New signups start disabled until confirm / admin Enable |
| Two-factor required | Users must enroll TOTP before normal use |

Users can enroll TOTP themselves; admins can **reset 2FA**. Sessions: list / revoke under the user.

User's personal page (details):

| Action | Who |
|--------|-----|
| Change password / email | User |
| Enroll / disable TOTP | User; admin can **reset 2FA** |
| List / revoke sessions | User (self) and admin (per user) |

---

## User preferences

These are **per-user**, not admin transcoding settings. Users edit them under the avatar menu → **User**.

Client chrome (theme, UI language, sidebar collapse) is remembered locally in the browser.

### Account page layout

| Card | Contents |
|------|----------|
| **Profile** \| **Change email** | Display name / username / email / role; change email |
| **Change password** \| **Setup TOTP** | Password + optional authenticator |
| **Playback settings** | Player features, audio language priority, subtitle preferences (one save) |
| **Sessions** | List / revoke signed-in devices |

Custom playback toggles and language lists **default off / empty** until the user opts in.

### Playback settings

**Account → Playback settings**

#### Player features

| Setting | Default | Description |
|---------|---------|-------------|
| **Auto-skip intro** | Off | When a known intro window is entered, seek past it once (Undo toast + keyboard `S`) |
| **Auto-next episode** | Off | When the **file ends**, navigate to the next episode if present — not near-end / credits |

#### Audio language priority

Ordered ISO language codes (e.g. `en`, `ru`, `ja`). Used when choosing the **default audio track for remux / HLS encode** (and the DEFAULT flag on the HLS master playlist). **Direct Play** does not re-pick tracks — the client plays the file as-is.

| Behavior | Detail |
|----------|--------|
| Empty list (default) | Preference off — file’s default / first suitable track |
| Match | Commentary / descriptive tracks are skipped when a non-commentary alternative exists |
| Codes | Case-insensitive; short codes can match longer tags (e.g. `en` ↔ `eng`); no hard cap on list length |

#### Subtitle preferences

| Setting | Default | Description |
|---------|---------|-------------|
| **Auto-enable captions** | Off | When **off**, captions stay hidden even if the file marks a track as default. When **on**, preferred languages below are applied when available; otherwise the file default is left alone |
| **Subtitle language priority** | Empty | Shown only when auto-enable is on. Separate from audio. If none of the preferred languages exist among available tracks, the file default is kept |

API: `GET` / `PATCH` `/api/me/playback-preferences` (`audioLanguages`, `autoSkipIntro`, `autoNextEpisode`, `autoEnableSubtitles`, `subtitleLanguages`).
