package httpapi

import (
	"context"
	"sudoStream/internal/auth/oidc"
	"sudoStream/internal/dlna"
	"sudoStream/internal/favorite"
	"sudoStream/internal/homeshelf"
	"sudoStream/internal/maintenance"
	"sudoStream/internal/network"
	"sudoStream/internal/provider"
	"sudoStream/internal/skipsegment"
	"sudoStream/internal/transcode"
	"sudoStream/internal/trash"
	"sudoStream/internal/usersub"
	"time"
)

// RouteConfig configures HTTP route registration.
type RouteConfig struct {
	CookieSecure      bool
	MediaRoot         string
	DBPing            func(context.Context) error
	TranscodeSettings transcode.SettingsStore
	NetworkSettings   network.SettingsStore
	NetworkLive       *network.Live
	Maintenance       *maintenance.Service
	Providers         *provider.Service
	ProviderArtifacts provider.ArtifactStore
	ProviderCache     *provider.Cache
	Favorite          *favorite.Service
	HomeShelf         *homeshelf.Service
	Trash             *trash.Service
	UserSubtitle      *usersub.Service
	SkipIntro         *skipsegment.Service
	DLNASettings      dlna.SettingsStore
	DLNAController    *dlna.Controller
	OIDC              *oidc.Provider
	// PlayGrantTTL is SUDOSTREAM_PLAY_GRANT_TTL. Zero uses playgrant.DefaultTTL.
	PlayGrantTTL time.Duration
	// WatchTogetherTTL is SUDOSTREAM_WATCH_TOGETHER_TTL. Zero uses together.DefaultTTL.
	WatchTogetherTTL time.Duration
}
