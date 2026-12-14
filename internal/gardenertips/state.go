// Package gardenertips handles optional notices on interactive Security scan reads.
package gardenertips

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/cfgdir"
)

const week = 7 * 24 * time.Hour

// A login can change tokens, contexts and organizations. Only the authenticated
// person's id on this server identifies their preference. No credentials,
// identifiers or findings are written to disk.
type profile struct {
	dir string
	org string
}

func key(a, b string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(a+"\x00"+b)))
}

func forUser(server, user, org string) profile {
	return profile{
		dir: cfgdir.Join("gardener-tips", key(strings.TrimRight(server, "/"), user)),
		org: org,
	}
}

func (p profile) disable() error {
	if p.dir == "" {
		return errors.New("no CLI configuration directory")
	}
	return os.MkdirAll(filepath.Join(p.dir, "off"), 0700)
}

func (p profile) due(alias string, now time.Time) bool {
	if p.dir == "" {
		return false
	}
	if _, err := os.Lstat(filepath.Join(p.dir, "off")); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	b, err := os.ReadFile(filepath.Join(p.dir, key(p.org, alias)))
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	last, parseErr := time.Parse(time.RFC3339Nano, string(b))
	return err == nil && parseErr == nil && now.Sub(last) >= week
}

// A non-blocking, cross-process claim. Recheck after the network reads, under
// the lock. Never print on contention or if recording the notice fails.
func (p profile) claim(alias string, now time.Time) bool {
	if p.dir == "" || os.MkdirAll(p.dir, 0700) != nil {
		return false
	}
	path := filepath.Join(p.dir, key(p.org, alias))
	lock := path + ".lock"
	if os.Mkdir(lock, 0700) != nil {
		return false
	}
	defer os.Remove(lock)
	return p.due(alias, now) && os.WriteFile(path, []byte(now.UTC().Format(time.RFC3339Nano)), 0600) == nil
}
