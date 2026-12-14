package gardenertips

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/cfgdir"
)

func TestWeeklyClaim(t *testing.T) {
	t.Cleanup(cfgdir.SetForTest(t.TempDir()))
	now := time.Date(2026, 12, 14, 23, 45, 0, 123, time.UTC)
	p := forUser("https://example.com/", "alice", "org")
	for _, at := range []time.Time{now, now.Add(week), now.Add(2*week + time.Second)} {
		var count atomic.Int32
		var wg sync.WaitGroup
		for range 32 {
			wg.Go(func() {
				if p.claim("shop", at) {
					count.Add(1)
				}
			})
		}
		wg.Wait()
		if count.Load() != 1 || p.claim("shop", at.Add(week-time.Nanosecond)) || p.claim("shop", at.Add(-time.Hour)) {
			t.Fatalf("claims at %v = %d, expected exactly one in the next seven days", at, count.Load())
		}
	}
	if !p.claim("other", now) || !forUser("https://example.com", "alice", "org2").claim("shop", now) ||
		!forUser("https://example.com", "bob", "org").claim("shop", now) {
		t.Fatal("apps, organizations and people must have separate budgets")
	}
}

func TestOptOutAndUnreadableState(t *testing.T) {
	t.Cleanup(cfgdir.SetForTest(t.TempDir()))
	now := time.Now()
	p := forUser("server", "alice", "org")
	if !p.claim("shop", now) {
		t.Fatal("initial notice missing")
	}
	if err := os.WriteFile(filepath.Join(p.dir, key("org", "shop")), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if p.claim("shop", now.Add(week)) {
		t.Fatal("invalid record treated as missing")
	}
	for range 2 {
		if err := p.disable(); err != nil {
			t.Fatal(err)
		}
	}
	if forUser("server/", "alice", "org2").claim("other", now.Add(20*week)) ||
		!forUser("server", "bob", "org").claim("shop", now) ||
		!forUser("another", "alice", "org").claim("shop", now) {
		t.Fatal("opt-out must apply only to this person, across all apps and organizations")
	}
}
