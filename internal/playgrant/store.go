// Package playgrant mints unguessable playback URLs for devices that cannot
// send an Authorization header. The id is the credential. It is not the HLS
// cache key and it is not derived from the file path.
package playgrant

import (
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// DefaultTTL is the play-grant lifetime when SUDOSTREAM_PLAY_GRANT_TTL is unset.
const DefaultTTL = 8 * time.Hour

const idPrefix = "g/"

// Mode selects which unauthenticated route may serve the grant.
type Mode string

const (
	// ModeHLS serves /api/play/g/{id}/….
	ModeHLS Mode = "hls"
	// ModeDirect serves /api/stream/g/{id}.
	ModeDirect Mode = "direct"
)

// Grant is a single play credential bound to one user and one media path.
type Grant struct {
	ID        string
	UserID    string
	MediaPath string
	Mode      Mode
	ExpiresAt time.Time
}

// Store keeps live grants in memory. A process restart drops them.
type Store struct {
	mu    sync.Mutex
	ttl   time.Duration
	byID  map[string]Grant
	byKey map[string]string
}

// NewStore returns an empty store. A non-positive ttl uses DefaultTTL.
func NewStore(ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	return &Store{
		ttl:   ttl,
		byID:  map[string]Grant{},
		byKey: map[string]string{},
	}
}

// Mint returns the live grant for this user, path, and mode. An unexpired grant
// is reused so playback polling does not rotate the URL. created is true only
// when a new id is issued.
func (s *Store) Mint(userID, mediaPath string, mode Mode, now time.Time) (Grant, bool) {
	if s == nil {
		return Grant{}, false
	}

	mediaPath = normalizeMediaPath(mediaPath)
	key := grantKey(userID, mediaPath, mode)
	now = now.UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	if id, ok := s.byKey[key]; ok {
		grant := s.byID[id]
		if now.Before(grant.ExpiresAt) {
			return grant, false
		}

		delete(s.byID, id)
		delete(s.byKey, key)
	}

	grant := Grant{
		ID:        uuid.NewString(),
		UserID:    userID,
		MediaPath: mediaPath,
		Mode:      mode,
		ExpiresAt: now.Add(s.ttl),
	}
	s.byID[grant.ID] = grant
	s.byKey[key] = grant.ID

	return grant, true
}

// TTL is the lifetime used by Mint. Issue uses the caller's deadline instead.
func (s *Store) TTL() time.Duration {
	if s == nil {
		return DefaultTTL
	}

	return s.ttl
}

// Issue creates a grant that expires at expiresAt and is not reused by Mint.
// A room uses this so the host's normal play URL stays a different secret, and
// so the media URL cannot outlive the room.
func (s *Store) Issue(userID, mediaPath string, mode Mode, now, expiresAt time.Time) (Grant, bool) {
	if s == nil {
		return Grant{}, false
	}

	now = now.UTC()
	expiresAt = expiresAt.UTC()
	if !expiresAt.After(now) {
		return Grant{}, false
	}

	grant := Grant{
		ID:        uuid.NewString(),
		UserID:    userID,
		MediaPath: normalizeMediaPath(mediaPath),
		Mode:      mode,
		ExpiresAt: expiresAt,
	}

	s.mu.Lock()
	s.byID[grant.ID] = grant
	s.mu.Unlock()

	return grant, true
}

// Lookup returns a grant that has not expired. Unknown and expired ids both miss.
func (s *Store) Lookup(grantID string, now time.Time) (Grant, bool) {
	if s == nil || grantID == "" {
		return Grant{}, false
	}

	now = now.UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	grant, ok := s.byID[grantID]
	if !ok {
		return Grant{}, false
	}

	if !now.Before(grant.ExpiresAt) {
		delete(s.byID, grantID)
		delete(s.byKey, grantKey(grant.UserID, grant.MediaPath, grant.Mode))

		return Grant{}, false
	}

	return grant, true
}

// Split reports whether raw is a grant path `g/{uuid}` or `g/{uuid}/{resource}`.
func Split(raw string) (string, string, bool) {
	raw = strings.TrimPrefix(raw, "/")
	rest, found := strings.CutPrefix(raw, idPrefix)
	if !found || rest == "" {
		return "", "", false
	}

	id, resource, _ := strings.Cut(rest, "/")
	_, err := uuid.Parse(id)
	if err != nil {
		return "", "", false
	}

	return id, resource, true
}

func grantKey(userID, mediaPath string, mode Mode) string {
	return userID + "\x00" + mediaPath + "\x00" + string(mode)
}

func normalizeMediaPath(mediaPath string) string {
	return strings.Trim(mediaPath, "/")
}
