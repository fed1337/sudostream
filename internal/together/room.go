// Package together stores watch-together rooms in memory.
// A process restart drops every room. The room id is the join secret.
package together

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// MaxMembers is the room cap, including the host. It is not an env.
	MaxMembers = 8
	// DefaultTTL is the room lifetime when SUDOSTREAM_WATCH_TOGETHER_TTL is unset.
	DefaultTTL = 8 * time.Hour

	// EventPlayhead carries only the shared playhead.
	EventPlayhead = "playhead"
	// EventMembers carries the current member count.
	EventMembers = "members"
	// EventClosed tells subscribers the room is gone.
	EventClosed = "closed"
)

var (
	// ErrNotFound means the room id is unknown or its lifetime has ended.
	ErrNotFound = errors.New("watch room not found")
	// ErrFull means the room is already at MaxMembers.
	ErrFull = errors.New("watch room is full")
	// ErrNotHost means a guest tried to end the room.
	ErrNotHost = errors.New("only the host can end the room")
	// ErrNotMember means the caller has not joined.
	ErrNotMember = errors.New("not a room member")
)

// Playhead is the one shared playback position. Quality, audio, and subtitles
// are not part of it.
type Playhead struct {
	Playing         bool      `json:"playing"`
	PositionSeconds float64   `json:"positionSeconds"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Seq             int64     `json:"seq"`
}

// Room is a snapshot safe to leave the store lock.
type Room struct {
	ID            string
	HostUserID    string
	HostMemberID  string
	MediaPath     string
	PlayMethod    string
	ExpiresAt     time.Time
	MemberCount   int
	Playhead      Playhead
	HLSGrantID    string
	DirectGrantID string
}

// Event is one SSE message. Playhead events leave MemberCount unused.
type Event struct {
	Kind        string
	Playhead    Playhead
	MemberCount int
}

// Store keeps live rooms. Hooks run outside the lock and may be nil.
type Store struct {
	mu            sync.Mutex
	ttl           time.Duration
	rooms         map[string]*roomSession
	nextSub       uint64
	OnRoomCreated func()
	OnRoomClosed  func()
	OnPlayhead    func()
}

type roomSession struct {
	id            string
	hostUserID    string
	hostMemberID  string
	mediaPath     string
	playMethod    string
	expiresAt     time.Time
	members       map[string]struct{}
	playhead      Playhead
	hlsGrantID    string
	directGrantID string
	subs          map[uint64]chan Event
}

// NewStore returns an empty store. A non-positive ttl uses DefaultTTL.
func NewStore(ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	return &Store{
		ttl:   ttl,
		rooms: map[string]*roomSession{},
	}
}

// Create opens a room and counts the host as the first member.
// The returned member id is the host's. created is false when the store is nil.
func (s *Store) Create(hostUserID, mediaPath, playMethod string, now time.Time) (Room, bool) {
	if s == nil || hostUserID == "" || mediaPath == "" {
		return Room{}, false
	}

	now = now.UTC()
	memberID := uuid.NewString()
	session := &roomSession{
		id:           uuid.NewString(),
		hostUserID:   hostUserID,
		hostMemberID: memberID,
		mediaPath:    mediaPath,
		playMethod:   playMethod,
		expiresAt:    now.Add(s.ttl),
		members:      map[string]struct{}{memberID: {}},
		playhead:     Playhead{UpdatedAt: now},
		subs:         map[uint64]chan Event{},
	}

	s.mu.Lock()
	s.rooms[session.id] = session
	snap := session.snapshot()
	s.mu.Unlock()
	s.notify(s.OnRoomCreated)

	return snap, true
}

// Get returns a room that has not expired. An expired id is closed and misses.
func (s *Store) Get(roomID string, now time.Time) (Room, bool) {
	if s == nil {
		return Room{}, false
	}

	s.mu.Lock()
	session, targets, ok := s.liveLocked(roomID, now)
	if !ok {
		s.mu.Unlock()
		s.afterDrop(targets)

		return Room{}, false
	}

	snap := session.snapshot()
	s.mu.Unlock()

	return snap, true
}

// Join adds a member or refreshes one that is already in the room.
// An empty memberID allocates a new id. The returned id is the one that joined.
func (s *Store) Join(roomID, memberID string, now time.Time) (Room, string, error) {
	if s == nil {
		return Room{}, "", ErrNotFound
	}

	s.mu.Lock()
	session, targets, ok := s.liveLocked(roomID, now)
	if !ok {
		s.mu.Unlock()
		s.afterDrop(targets)

		return Room{}, "", ErrNotFound
	}

	if memberID != "" {
		if _, exists := session.members[memberID]; exists {
			snap := session.snapshot()
			s.mu.Unlock()

			return snap, memberID, nil
		}
	}

	if len(session.members) >= MaxMembers {
		s.mu.Unlock()

		return Room{}, "", ErrFull
	}

	if memberID == "" {
		memberID = uuid.NewString()
	}

	session.members[memberID] = struct{}{}
	snap := session.snapshot()
	s.broadcastLocked(session, Event{Kind: EventMembers, MemberCount: snap.MemberCount})
	s.mu.Unlock()

	return snap, memberID, nil
}

// Leave removes a guest. The host leaving does not end the room: the link
// stays until the lifetime set at create, an explicit end, or a missing file.
// A member that is already gone is a no-op so a repeated leave is safe.
func (s *Store) Leave(roomID, memberID string, now time.Time) (bool, error) {
	if s == nil || memberID == "" {
		return false, ErrNotMember
	}

	s.mu.Lock()
	session, targets, ok := s.liveLocked(roomID, now)
	if !ok {
		s.mu.Unlock()
		s.afterDrop(targets)

		return false, ErrNotFound
	}

	if _, exists := session.members[memberID]; !exists {
		s.mu.Unlock()

		return false, nil
	}

	if memberID == session.hostMemberID {
		s.mu.Unlock()

		return false, nil
	}

	delete(session.members, memberID)
	s.broadcastLocked(session, Event{Kind: EventMembers, MemberCount: len(session.members)})
	s.mu.Unlock()

	return false, nil
}

// End deletes the room when hostUserID is the host.
func (s *Store) End(roomID, hostUserID string, now time.Time) error {
	if s == nil {
		return ErrNotFound
	}

	s.mu.Lock()
	session, targets, ok := s.liveLocked(roomID, now)
	if !ok {
		s.mu.Unlock()
		s.afterDrop(targets)

		return ErrNotFound
	}

	if session.hostUserID != hostUserID {
		s.mu.Unlock()

		return ErrNotHost
	}

	targets = s.dropLocked(roomID)
	s.mu.Unlock()
	s.afterDrop(targets)

	return nil
}

// Close deletes a room without a host check. Used when the file is gone.
func (s *Store) Close(roomID string) {
	if s == nil {
		return
	}

	s.mu.Lock()
	targets := s.dropLocked(roomID)
	s.mu.Unlock()
	s.afterDrop(targets)
}

// UpdatePlayhead stores the latest play, pause, or seek. The caller must be a member.
func (s *Store) UpdatePlayhead(
	roomID, memberID string,
	playing bool,
	position float64,
	now time.Time,
) (Playhead, error) {
	if s == nil || memberID == "" {
		return Playhead{}, ErrNotMember
	}

	s.mu.Lock()
	session, targets, ok := s.liveLocked(roomID, now)
	if !ok {
		s.mu.Unlock()
		s.afterDrop(targets)

		return Playhead{}, ErrNotFound
	}

	if _, exists := session.members[memberID]; !exists {
		s.mu.Unlock()

		return Playhead{}, ErrNotMember
	}

	session.playhead.Seq++
	session.playhead.Playing = playing
	session.playhead.PositionSeconds = position
	session.playhead.UpdatedAt = now.UTC()
	head := session.playhead
	s.broadcastLocked(session, Event{Kind: EventPlayhead, Playhead: head})
	s.mu.Unlock()
	s.notify(s.OnPlayhead)

	return head, nil
}

// SetGrants records the play-grant ids minted for this room.
func (s *Store) SetGrants(roomID, hlsID, directID string) bool {
	if s == nil {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.rooms[roomID]
	if !ok {
		return false
	}

	session.hlsGrantID = hlsID
	session.directGrantID = directID

	return true
}

// Subscribe returns the room's event channel. The cancel func detaches it.
// A nil channel means the room is gone.
func (s *Store) Subscribe(roomID string, now time.Time) (<-chan Event, func()) {
	if s == nil {
		return nil, func() {}
	}

	s.mu.Lock()
	session, targets, ok := s.liveLocked(roomID, now)
	if !ok {
		s.mu.Unlock()
		s.afterDrop(targets)

		return nil, func() {}
	}

	s.nextSub++
	subID := s.nextSub
	eventCh := make(chan Event, MaxMembers)
	session.subs[subID] = eventCh
	s.mu.Unlock()

	cancel := func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		current, exists := s.rooms[roomID]
		if !exists {
			return
		}

		delete(current.subs, subID)
	}

	return eventCh, cancel
}

func (s *Store) liveLocked(roomID string, now time.Time) (*roomSession, []chan Event, bool) {
	session, ok := s.rooms[roomID]
	if !ok {
		return nil, nil, false
	}

	if now.Before(session.expiresAt) {
		return session, nil, true
	}

	return nil, s.dropLocked(roomID), false
}

func (s *Store) dropLocked(roomID string) []chan Event {
	session, ok := s.rooms[roomID]
	if !ok {
		return nil
	}

	delete(s.rooms, roomID)
	targets := make([]chan Event, 0, len(session.subs))
	for _, ch := range session.subs {
		targets = append(targets, ch)
	}

	return targets
}

// afterDrop publishes closed when a room was actually removed.
// A missing id returns a nil slice and must not move the gauge.
func (s *Store) afterDrop(targets []chan Event) {
	if targets == nil {
		return
	}

	publish(targets, Event{Kind: EventClosed})
	s.notify(s.OnRoomClosed)
}

func (s *Store) broadcastLocked(session *roomSession, event Event) {
	targets := make([]chan Event, 0, len(session.subs))
	for _, ch := range session.subs {
		targets = append(targets, ch)
	}

	publish(targets, event)
}

func (session *roomSession) snapshot() Room {
	return Room{
		ID:            session.id,
		HostUserID:    session.hostUserID,
		HostMemberID:  session.hostMemberID,
		MediaPath:     session.mediaPath,
		PlayMethod:    session.playMethod,
		ExpiresAt:     session.expiresAt,
		MemberCount:   len(session.members),
		Playhead:      session.playhead,
		HLSGrantID:    session.hlsGrantID,
		DirectGrantID: session.directGrantID,
	}
}

func (s *Store) notify(hook func()) {
	if hook != nil {
		hook()
	}
}

func publish(targets []chan Event, event Event) {
	for _, ch := range targets {
		select {
		case ch <- event:
		default:
		}
	}
}
