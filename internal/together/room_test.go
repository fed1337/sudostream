package together

import (
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestStore_RoomLifecycle(t *testing.T) {
	t.Parallel()

	allure.Test(t, "watch room join cap stays when the host leaves", func(a *allure.Context) {
		t := a.T()
		store := NewStore(time.Hour)
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

		room, ok := store.Create("host", "films/a.mkv", "directPlay", now)
		if !ok || room.MemberCount != 1 || room.HostMemberID == "" {
			t.Fatalf("create: ok=%v room=%+v", ok, room)
		}

		again, memberID, err := store.Join(room.ID, room.HostMemberID, now)
		if err != nil || memberID != room.HostMemberID || again.MemberCount != 1 {
			t.Fatalf("host rejoin: err=%v count=%d", err, again.MemberCount)
		}

		for range MaxMembers - 1 {
			_, _, err = store.Join(room.ID, "", now.Add(time.Second))
			if err != nil {
				t.Fatalf("join: %v", err)
			}
		}

		_, _, err = store.Join(room.ID, "", now.Add(time.Second))
		if err != ErrFull {
			t.Fatalf("cap: got %v", err)
		}

		guestRoom, guestID, err := store.Join(room.ID, "", now)
		if err != ErrFull || guestID != "" {
			t.Fatalf("full join: room=%+v id=%q err=%v", guestRoom, guestID, err)
		}

		current, found := store.Get(room.ID, now)
		if !found || current.MemberCount != MaxMembers {
			t.Fatalf("count: found=%v %+v", found, current)
		}

		ended, err := store.Leave(room.ID, room.HostMemberID, now)
		if err != nil || ended {
			t.Fatalf("host leave: ended=%v err=%v", ended, err)
		}

		current, found = store.Get(room.ID, now)
		if !found || current.MemberCount != MaxMembers || current.MediaPath != "films/a.mkv" {
			t.Fatalf("host leave should keep the same file: found=%v %+v", found, current)
		}
	})
}

func TestStore_GuestLeaveKeepsRoom(t *testing.T) {
	t.Parallel()

	allure.Test(t, "a guest leaving does not end the watch room", func(a *allure.Context) {
		t := a.T()
		store := NewStore(time.Hour)
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		room, ok := store.Create("host", "films/a.mkv", "hls", now)
		if !ok {
			t.Fatal("create")
		}

		_, guestID, err := store.Join(room.ID, "", now)
		if err != nil {
			t.Fatalf("join: %v", err)
		}

		ended, err := store.Leave(room.ID, guestID, now)
		if err != nil || ended {
			t.Fatalf("guest leave: ended=%v err=%v", ended, err)
		}

		current, found := store.Get(room.ID, now)
		if !found || current.MemberCount != 1 {
			t.Fatalf("after guest leave: found=%v %+v", found, current)
		}

		ended, err = store.Leave(room.ID, guestID, now)
		if err != nil || ended {
			t.Fatalf("repeat leave: ended=%v err=%v", ended, err)
		}
	})
}

func TestStore_PlayheadLatestWins(t *testing.T) {
	t.Parallel()

	allure.Test(t, "the latest playhead update wins", func(a *allure.Context) {
		t := a.T()
		store := NewStore(time.Hour)
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		room, ok := store.Create("host", "films/a.mkv", "hls", now)
		if !ok {
			t.Fatal("create")
		}

		_, guestID, err := store.Join(room.ID, "", now)
		if err != nil {
			t.Fatalf("join: %v", err)
		}

		events, cancel := store.Subscribe(room.ID, now)
		defer cancel()

		first, err := store.UpdatePlayhead(room.ID, room.HostMemberID, true, 4, now)
		if err != nil || !first.Playing || first.Seq != 1 {
			t.Fatalf("first: %+v err=%v", first, err)
		}

		second, err := store.UpdatePlayhead(room.ID, guestID, false, 40, now.Add(time.Second))
		if err != nil || second.Playing || second.PositionSeconds != 40 || second.Seq != 2 {
			t.Fatalf("second: %+v err=%v", second, err)
		}

		if _, err = store.UpdatePlayhead(room.ID, "missing", true, 1, now); err != ErrNotMember {
			t.Fatalf("outsider: %v", err)
		}

		got := readPlayheads(t, events, 2)
		if got[1].Seq != 2 || got[1].PositionSeconds != 40 {
			t.Fatalf("events: %+v", got)
		}
	})
}

func TestStore_ExpiresAndEnd(t *testing.T) {
	t.Parallel()

	allure.Test(t, "an expired or ended watch room is a miss", func(a *allure.Context) {
		t := a.T()
		store := NewStore(time.Minute)
		if NewStore(0).ttl != DefaultTTL {
			t.Fatal("expected the default room lifetime")
		}

		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		room, ok := store.Create("host", "films/a.mkv", "directPlay", now)
		if !ok {
			t.Fatal("create")
		}

		events, cancel := store.Subscribe(room.ID, now)
		defer cancel()

		if err := store.End(room.ID, "guest", now); err != ErrNotHost {
			t.Fatalf("guest end: %v", err)
		}

		if err := store.End(room.ID, "host", now); err != nil {
			t.Fatalf("host end: %v", err)
		}

		select {
		case event := <-events:
			if event.Kind != EventClosed {
				t.Fatalf("event: %+v", event)
			}
		case <-time.After(time.Second):
			t.Fatal("expected a closed event")
		}

		if _, found := store.Get(room.ID, now); found {
			t.Fatal("expected the ended room to miss")
		}

		next, ok := store.Create("host", "films/a.mkv", "directPlay", now)
		if !ok {
			t.Fatal("recreate")
		}

		if _, found := store.Get(next.ID, next.ExpiresAt); found {
			t.Fatal("expected the room to miss at expiry")
		}
	})
}

func readPlayheads(t *testing.T, events <-chan Event, count int) []Playhead {
	t.Helper()

	got := make([]Playhead, 0, count)
	deadline := time.After(time.Second)
	for len(got) < count {
		select {
		case event := <-events:
			if event.Kind == EventPlayhead {
				got = append(got, event.Playhead)
			}
		case <-deadline:
			t.Fatalf("timed out with %d playheads", len(got))
		}
	}

	return got
}
