# sudoStream

[![CI](https://github.com/fed1337/sudostream/actions/workflows/ci.yml/badge.svg)](https://github.com/fed1337/sudostream/actions/workflows/ci.yml)
[![Release](https://github.com/fed1337/sudostream/actions/workflows/release.yml/badge.svg)](https://github.com/fed1337/sudostream/actions/workflows/release.yml)
[![codecov](https://codecov.io/github/fed1337/sudostream/graph/badge.svg?token=1JY6G8D0C4)](https://codecov.io/github/fed1337/sudostream)
[![Docs](https://img.shields.io/badge/docs-fed1337.github.io%2Fsudostream-blue)](https://fed1337.github.io/sudostream)

A lightweight self-hosted video/audio server. Browse the real folder tree, play in the browser, manual metadata editor,
automation opt-in. 

Family videos and files with broken tags stay visible, because browse follows the disk.
Catalog tiles, search, and posters appear after a metadata scan.

![Screenshot](docs/assets/sudostream-libraries.png)

## Features

| | |
|---|---|
| **Browse** | Explorer-style files table (sort, bulk actions) or catalog tiles; rich search |
| **Playback** | Direct Play → remux → HLS. Hardware acceleration: QSV, VA-API, NVENC, Rockchip |
| **Player** | Season & episode picker, next episode, chapters, subtitles, quality, resume, PiP, Chromecast, synced watch together |
| **Skip intro** | Skip button from chapter titles or from an audio-fingerprint job |
| **Metadata** | File tags + library overrides + optional providers. Save to the database or write supported fields into the file |
| **Access** | Local accounts, optional 2FA and OIDC, per-library create / read / update / delete |
| **Admin** | Cron and Run now jobs, recycle bin, prometheus metrics, logs |

## Quickstart

Needs Docker Engine and Compose v2. The release image is `ghcr.io/fed1337/sudostream:latest`.

```shell
mkdir sudostream && cd sudostream
wget https://raw.githubusercontent.com/fed1337/sudostream/refs/heads/master/compose.yml
# Paste into compose.yml before the first start:
openssl rand -hex 32      # SUDOSTREAM_JWT_SECRET
openssl rand -base64 32   # SUDOSTREAM_TOTP_ENCRYPTION_KEY
```

In [`compose.yml`](compose.yml):

1. Set those two secrets.
2. Change `SUDOSTREAM_ADMIN_EMAIL` and `SUDOSTREAM_ADMIN_PASSWORD`.
3. Point the media bind at your library. Default is `./media:/media:ro`. Use `:rw` if you want soft-delete or “save tags to file”.

```shell
mkdir -p cache logs trash
sudo chown 65532:65532 cache logs trash
docker compose up -d
```

[Full install notes](https://fed1337.github.io/sudostream/getting-started/install/)

### Hardware acceleration

Base `compose.yml` does not pass a GPU. Add **one** vendor overlay, then set the method under **Admin → Settings → Transcoding**. If hardware init fails, sudoStream falls back to software encode.

```shell
# Intel Quick Sync (QSV)
RENDER_GID=$(getent group render | cut -d: -f3) \
  docker compose -f compose.yml -f compose.qsv.yml up -d

# Intel / AMD VA-API
RENDER_GID=$(getent group render | cut -d: -f3) \
  docker compose -f compose.yml -f compose.vaapi.yml up -d

# NVIDIA NVENC (NVIDIA Container Toolkit on the host)
docker compose -f compose.yml -f compose.nvidia.yml up -d

# Rockchip RKMPP (RK3588-class BSP kernel)
docker compose -f compose.yml -f compose.rockchip.yml up -d
```

## Development

See [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Security

See [`SECURITY.md`](SECURITY.md) on reporting security issues.


## AI

The Go and TypeScript code in this repository were generated with AI assistance and may contain errors, omissions, or
unintended behavior.

## License

This software is licensed under MIT — see [`license`](license).

The official Docker image redistributes prebuilt **ffmpeg** and **ffprobe** binaries from
[Jellyfin FFmpeg](https://github.com/jellyfin/jellyfin-ffmpeg), licensed under GPLv3.
