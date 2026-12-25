## v0.11.0 (2026-12-24)

### BREAKING CHANGE

Create library requires an explicit library type.
photos and other are rejected. Migration 00035 rewrites those
rows to film and drops the column default.

### Feat

- keep film, series, and music library types only (#36)
- require explicit library type
- tooltip helpers in create library modals

### Fix

- modal headers keep space between text and the close button
- translate Zod form errors with app locale, drop unused zod-i18n-map

### Refactor

- use shadcn select, kbd breadcrumb

## v0.10.0 (2026-12-16)

### Feat

- search indexes and queries share one accent fold, with a startup backfill
- add shortcuts and help dialog
- add grouping and filters to search
- many improvements to explorer view
- redesign metadata dialog, add bulk edits
- canonical dedup golden tests, Grafana dashboard example update
- 1 file temporal guest sharing link with synced watch-together room over SSE with per-client audio, quality and subtitles

### Fix

- file save clear override for tags the container cannot store
- ffmpeg remux destroyed Matroska tag levels, repeated ACTORs, and CHARACTER tags
- keep rows even in explorer view
- various ui fixes
- ffmpeg MP4 tag remux dropped iTunMOVI/iTunEXTC cast and rating atoms
- metadata PATCH after a failed post-write probe surfaced as 500 instead of file-write failure
- playback used thin SQL-index caps and skipped HDR/color direct-play signals
- ffprobe-only MKV ingest lost target levels and multi-value people/genre tags
- in-place container edits did not advance mtime, so thumbnails/HLS/stored probe could stay stale
- reject passwords shorter than 8 characters on backend

### Refactor

- unify metadata GET/PATCH path resolution and stored-probe lookup
- transcode jobs accept optional pre-probed source and skip redundant ffprobe
- centralize ffmpeg remux (tags + stream handler_name) with atomic replace and mtime commit
- route POST metadata bulk and write-job through one wildcard handler (Gin constraint)
- expand canonical merge and search SQL presentation around stream facet columns
- metadata storage

## v0.9.0 (2026-12-09)

### Feat

- add subtitle mode preference (default, always off, always on per-user preferences with a language priority list)
- use /trash root instead of /media/.trash
- persist OIDC username and display name
- redesign user profile page, sidebar and topbar
- trash tree browsing & partial restore (#32)

### Fix

- flatten avatar ring and match surface bg

## v0.8.0 (2026-12-06)

### Feat

- admin trash bulk restore/purge (#31)

### Fix

- full service degradation when IdP discovery fails

## v0.7.1 (2026-11-27)

### Fix

- derive schedule enabled state from query cache
- hide Continue orphans without media_metadata and delete them on metadata scans
- drop resume/start over modal; silent seek if watch state exists

## v0.7.0 (2026-11-25)

### Feat

- add external OIDC SSO support (#27)
- add playback auto-skip/next user prefs

### Fix

- go-retry v0.7.0 failing build
- auto-play next episode after EOF auto-next
- prune watch/favorite on metadata.scan stale paths
- card border added for better visibility

### Refactor

- improve catalog and playback performance (#30)
- delete skipped test and update test suite (#29)

### Perf

- add in-process ACL cache with invalidation
- soft-delete media_metadata.trashed_at for catalog filters
- purge unused HLS cache after 15m idle
- reduce catalog/playback probe overhead

## v0.6.0 (2026-11-19)

### Feat

- HTML emails (#25)
- add docs link to app footer

### Fix

- UI fixes (#26)
- homepage displays folder name instead of library name
- favourite button not working on watched homepage list
- solid border for cards for better visibility
- administration -> libraries full row is now clickable

## v0.5.0 (2026-11-07)

### Feat

- add link to health check API from version string in app footer

### Fix

- strip trailing release group tags from series titles

## v0.4.1 (2026-11-06)

### Fix

- increase custom player buttons size

## v0.4.0 (2026-11-05)

### Feat

- update recycle bin retention logic (#14)
- add favicon and update app icon
- move recycle-bin retention to settings with UTC midnight auto-purge

### Fix

- hey-api not finding the openapi schema
- continuous HLS encoder with pause throttle and original-first Auto quality

## v0.3.0 (2026-11-03)

### Feat

- Improved form validation and error handling throughout the application
- Added translations for backend error messages
- Remember sidebar states across sessions

### Fix

- fix playback issues and enhance UX (#13)

### Refactor

- use native shadcn components

## v0.2.0 (2026-10-14)

### Feat

- skip intro chapter button and intro audio fingerprint detection job
- stereo downmixing algorithms
- user langauge preferences
- cancel maintenance jobs and show execution history on schedule
- inject build revision into binary

### Fix

- player episode picker S/E specials handling
- stop seek-back on watch progress save
- favourite button not working
- harden SMTP against content injection
- validate HLS access_token before reflection

### Refactor

- catalog denorm for O(result) list/show/season queries

## v0.1.0 (2026-09-22)

### Feat

- initial public release
