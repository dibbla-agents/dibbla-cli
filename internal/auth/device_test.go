package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The CLI half of device login (DIB-3315): the four outcomes the story names —
// approved, denied, expired, slow_down — against a server that answers like
// auth-service's /auth/device/*.

type fakeDeviceServer struct {
	answers []map[string]any // successive answers to /auth/device/token
	polls   int
	started startForm
}

type startForm map[string]string

func (f *fakeDeviceServer) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/device/code", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.started = startForm{"client_id": r.PostForm.Get("client_id"), "device_name": r.PostForm.Get("device_name")}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code": "dd_x", "user_code": "BCDF-GHJK",
			"verification_uri":          "https://app.example.com/device",
			"verification_uri_complete": "https://app.example.com/device?code=BCDF-GHJK",
			"expires_in":                600, "interval": 5,
		})
	})
	mux.HandleFunc("POST /auth/device/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("grant_type") != deviceGrantType || r.PostForm.Get("device_code") != "dd_x" {
			t.Errorf("token form = %v", r.PostForm)
		}
		a := f.answers[f.polls]
		f.polls++
		if _, ok := a["access_token"]; !ok {
			w.WriteHeader(http.StatusBadRequest)
		}
		_ = json.NewEncoder(w).Encode(a)
	})
	return mux
}

func runDevice(t *testing.T, answers ...map[string]any) (*CLISession, error, []time.Duration, *fakeDeviceServer) {
	t.Helper()
	f := &fakeDeviceServer{answers: answers}
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	var slept []time.Duration
	flow := &DeviceFlow{APIBaseURL: srv.URL, Sleep: func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}}
	dc, err := flow.Start(context.Background(), "build-box")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if dc.UserCode != "BCDF-GHJK" || dc.VerificationURI != "https://app.example.com/device" {
		t.Fatalf("code = %+v", dc)
	}
	s, err := flow.Poll(context.Background(), dc)
	return s, err, slept, f
}

func TestDeviceLoginApproved(t *testing.T) {
	s, err, slept, f := runDevice(t,
		map[string]any{"error": "authorization_pending"},
		map[string]any{"access_token": "ds_abc", "token_type": "Bearer", "cli_session_id": "cs_1"},
	)
	if err != nil || s.Token != "ds_abc" || s.ID != "cs_1" {
		t.Fatalf("session=%+v err=%v", s, err)
	}
	if len(slept) != 2 || slept[0] != 5*time.Second {
		t.Fatalf("slept %v, want the 5 s interval before each poll", slept)
	}
	if f.started["client_id"] != "dibbla-cli" || f.started["device_name"] != "build-box" {
		t.Fatalf("start form = %v", f.started)
	}
}

func TestDeviceLoginDenied(t *testing.T) {
	_, err, _, _ := runDevice(t, map[string]any{"error": "access_denied"})
	var de *DeviceLoginError
	if !errors.As(err, &de) || de.Code != "access_denied" {
		t.Fatalf("err = %v", err)
	}
}

func TestDeviceLoginExpired(t *testing.T) {
	_, err, _, _ := runDevice(t, map[string]any{"error": "authorization_pending"}, map[string]any{"error": "expired_token"})
	var de *DeviceLoginError
	if !errors.As(err, &de) || de.Code != "expired_token" {
		t.Fatalf("err = %v", err)
	}
}

func TestDeviceLoginSlowDownKeepsTheLongerInterval(t *testing.T) {
	_, _, slept, _ := runDevice(t,
		map[string]any{"error": "slow_down", "interval": 10},
		map[string]any{"error": "authorization_pending"},
		map[string]any{"error": "slow_down"}, // no interval: add 5 s ourselves
		map[string]any{"access_token": "ds_abc", "cli_session_id": "cs_1"},
	)
	want := []time.Duration{5 * time.Second, 10 * time.Second, 10 * time.Second, 15 * time.Second}
	if len(slept) != len(want) {
		t.Fatalf("slept %v, want %v", slept, want)
	}
	for i := range want {
		if slept[i] != want[i] {
			t.Fatalf("slept %v, want %v", slept, want)
		}
	}
}

func TestDeviceLoginOnAnOlderServer(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	_, err := (&DeviceFlow{APIBaseURL: srv.URL}).Start(context.Background(), "x")
	if !errors.Is(err, ErrDeviceUnsupported) {
		t.Fatalf("err = %v, want ErrDeviceUnsupported", err)
	}
	// An SPA fallback answers 200 with HTML: the same thing.
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<!doctype html><html></html>"))
	}))
	t.Cleanup(html.Close)
	if _, err := (&DeviceFlow{APIBaseURL: html.URL}).Start(context.Background(), "x"); !errors.Is(err, ErrDeviceUnsupported) {
		t.Fatalf("html err = %v", err)
	}
}
