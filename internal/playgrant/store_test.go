package playgrant

import (
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestStore_MintReusesUntilExpiry(t *testing.T) {
	t.Parallel()

	allure.Test(t, "play grant mint reuses one id until it expires", func(a *allure.Context) {
		t := a.T()
		store := NewStore(time.Hour)
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

		first, created := store.Mint("user-1", "/films/a.mkv", ModeHLS, now)
		if !created || first.ID == "" {
			t.Fatalf("first mint: created=%v id=%q", created, first.ID)
		}

		second, created := store.Mint("user-1", "films/a.mkv", ModeHLS, now.Add(time.Minute))
		if created || second.ID != first.ID {
			t.Fatalf("reuse: created=%v id=%q want %q", created, second.ID, first.ID)
		}

		otherUser, created := store.Mint("user-2", "films/a.mkv", ModeHLS, now)
		if !created || otherUser.ID == first.ID {
			t.Fatalf("other user should mint a new id: %+v created=%v", otherUser, created)
		}

		direct, created := store.Mint("user-1", "films/a.mkv", ModeDirect, now)
		if !created || direct.ID == first.ID {
			t.Fatalf("direct mode should mint a new id: %+v created=%v", direct, created)
		}

		expiredAt := first.ExpiresAt.Add(time.Second)
		if _, ok := store.Lookup(first.ID, expiredAt); ok {
			t.Fatal("expected expired grant to miss")
		}

		renewed, created := store.Mint("user-1", "films/a.mkv", ModeHLS, expiredAt)
		if !created || renewed.ID == first.ID {
			t.Fatalf("renew: created=%v id=%q", created, renewed.ID)
		}
	})
}

func TestStore_IssueSkipsMintReuse(t *testing.T) {
	t.Parallel()

	allure.Test(t, "issued play grants expire on the caller's deadline and are not reused", func(a *allure.Context) {
		t := a.T()
		store := NewStore(2 * time.Hour)
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		deadline := now.Add(30 * time.Minute)

		issued, ok := store.Issue("user-1", "films/a.mkv", ModeDirect, now, deadline)
		if !ok || !issued.ExpiresAt.Equal(deadline) {
			t.Fatalf("issue: ok=%v expires=%s", ok, issued.ExpiresAt)
		}

		minted, created := store.Mint("user-1", "films/a.mkv", ModeDirect, now)
		if !created || minted.ID == issued.ID {
			t.Fatalf("mint reused an issued grant: %+v created=%v", minted, created)
		}

		if _, found := store.Lookup(issued.ID, deadline); found {
			t.Fatal("expected the issued grant to miss at its deadline")
		}

		if _, found := store.Issue("user-1", "films/a.mkv", ModeHLS, now, now); found {
			t.Fatal("expected a non-positive lifetime to be rejected")
		}
	})
}

func TestStore_LookupUnknownMisses(t *testing.T) {
	t.Parallel()

	allure.Test(t, "play grant lookup misses unknown ids", func(a *allure.Context) {
		t := a.T()
		store := NewStore(0)
		if store.ttl != DefaultTTL {
			t.Fatalf("ttl: got %s want %s", store.ttl, DefaultTTL)
		}

		if _, ok := store.Lookup("nope", time.Now()); ok {
			t.Fatal("expected miss")
		}
	})
}

func TestSplit_GrantPath(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		raw      string
		wantID   string
		wantRest string
		wantOK   bool
	}{
		{
			name:     "master",
			raw:      "/g/6ba7b810-9dad-11d1-80b4-00c04fd430c8/master.m3u8",
			wantID:   "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
			wantRest: "master.m3u8",
			wantOK:   true,
		},
		{
			name:     "nested segment",
			raw:      "g/6ba7b810-9dad-11d1-80b4-00c04fd430c8/0/seg.ts",
			wantID:   "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
			wantRest: "0/seg.ts",
			wantOK:   true,
		},
		{
			name:   "direct",
			raw:    "g/6ba7b810-9dad-11d1-80b4-00c04fd430c8",
			wantID: "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
			wantOK: true,
		},
		{name: "media path", raw: "films/a.mkv/master.m3u8"},
		{name: "not a uuid", raw: "g/not-a-uuid/master.m3u8"},
	} {
		allure.Test(t, "play grant path split — "+tc.name, func(a *allure.Context) {
			t := a.T()
			id, resource, ok := Split(tc.raw)
			if ok != tc.wantOK || id != tc.wantID || resource != tc.wantRest {
				t.Fatalf("split %q: id=%q resource=%q ok=%v", tc.raw, id, resource, ok)
			}
		})
	}
}
