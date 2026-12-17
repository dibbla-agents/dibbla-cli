package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMaintenanceAsk(t *testing.T) {
	t.Setenv("CI", "true")
	const head = `event: conversation
data: {"conversation_id":"gcv_one","channel":"cli","apps":["shop"],"app":"shop"}

event: details
data: {"status":"running"}

`
	const delta = `event: delta
data: {"text":"Seven "}

event: delta
data: {"text":"visits."}

`
	const done = `event: done
data: {"stop_reason":"end_turn"}

`
	const ok = head + delta + done
	for _, tc := range []struct {
		name          string
		status        int
		stream        string
		asJSON, quiet bool
		code          int
	}{
		{"pipe", 200, ok, false, false, 0},
		{"quiet", 200, ok, false, true, 0},
		{"json", 200, strings.ReplaceAll(ok, "\n", "\r\n"), true, false, 0},
		{"cut", 200, head + delta, true, false, 1},
		{"cut event", 200, strings.TrimSuffix(ok, "\n"), false, false, 1},
		{"wrong app", 200, strings.ReplaceAll(ok, "shop", "blog"), true, false, 1},
		{"truncated", 200, strings.Replace(ok, "end_turn", "max_tokens", 1), false, false, 1},
		{"empty", 200, head + done, false, true, 1},
		{"malformed", 200, head + "event: delta\ndata: {\n\n" + delta + done, false, false, 1},
		{"error", 200, head + delta + "event: error\ndata: {}\n\n", false, false, 1},
		{"late error", 200, ok + "event: error\ndata: {}\n\n", true, false, 1},
		{"rate", 429, "", true, false, 6},
		{"gate", 404, "", false, false, 4},
		{"forbidden", 403, "", false, false, 3},
		{"gateway", 502, `{"error":{"code":"GARDENER_STREAM_FAILED"}}`, false, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				if r.Method != "POST" || r.URL.Path != "/api/deploy/gardener/conversation" || r.Header.Get("Authorization") != "Bearer test-token" || json.NewDecoder(r.Body).Decode(&body) != nil || body["app"] != "shop" || body["channel"] != "cli" || body["message"] != "Visits?" || len(body) != 3 {
					t.Error("wrong request")
				}
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				w.Header().Set("Retry-After", "37")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.stream)
			}))
			defer server.Close()
			var out, stderr bytes.Buffer
			code := runMaintenanceAsk(context.Background(), &out, &stderr, server.URL, "test-token", []string{"Visits?"}, "shop", "", tc.asJSON, tc.quiet)
			// Only a plain answer says how to follow up, on stderr.
			followUp := code == 0 && !tc.asJSON && !tc.quiet
			if code != tc.code || (code == 0 && !followUp) != (stderr.Len() == 0) {
				t.Fatalf("code %d, stderr %s", code, stderr.String())
			}
			if followUp && stderr.String() != "\nFollow up: dibbla apps maintenance ask \"…\" --conversation gcv_one --app shop\n" {
				t.Fatalf("follow-up line: %q", stderr.String())
			}
			if tc.status == 429 && !strings.Contains(stderr.String(), "37 seconds") {
				t.Fatal(stderr.String())
			}
			switch {
			case tc.quiet || tc.code != 0:
				if out.Len() != 0 {
					t.Fatal(out.String())
				}
			case tc.asJSON:
				var v struct {
					Text, Channel  string
					ConversationID string `json:"conversation_id"`
					Details        struct{ Status string }
				}
				if json.Unmarshal(out.Bytes(), &v) != nil || v.Text != "Seven visits." || v.Channel != "cli" || v.ConversationID != "gcv_one" || v.Details.Status != "running" {
					t.Fatal(out.String())
				}
			default:
				if out.String() != "Seven visits.\n" {
					t.Fatal(out.String())
				}
			}
		})
	}
}

func TestMaintenanceAskInterrupt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 2 || body["channel"] != "cli" || body["message"] != "Status?" {
			t.Error("overview must omit app")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: conversation\ndata: {\"channel\":\"cli\",\"apps\":[\"shop\"],\"conversation_id\":\"c\"}\n\n")
		w.(http.Flusher).Flush()
		cancel()
		// Hold the stream open until the client goes: ending it here races
		// the cancel, and EOF first reads as an incomplete answer (exit 1).
		<-r.Context().Done()
	}))
	defer server.Close()
	var out, stderr bytes.Buffer
	if code := runMaintenanceAsk(ctx, &out, &stderr, server.URL, "token", []string{"Status?"}, "", "", true, false); code != 130 || out.Len() != 0 {
		t.Fatalf("%d: %s", code, &stderr)
	}
	timeout, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	if code := runMaintenanceAsk(timeout, &out, &stderr, server.URL, "token", []string{"Status?"}, "", "", true, false); code != 7 || out.Len() != 0 {
		t.Fatal(code)
	}
	for _, args := range [][]string{nil, {" "}, {"two", "args"}, {strings.Repeat("ö", 8001)}} {
		if code := runMaintenanceAsk(ctx, &out, &stderr, server.URL, "token", args, "", "", true, false); code != 5 || out.Len() != 0 {
			t.Fatal(code)
		}
	}
}

// DIB-3332: a follow-up sends the conversation id and reads only an answer
// in that conversation; an id Gardener no longer knows says how to start
// again.
func TestMaintenanceAskFollowUp(t *testing.T) {
	t.Setenv("CI", "true")
	answer := func(id string, limit bool) string {
		done := `{"stop_reason":"end_turn"}`
		if limit {
			done = `{"stop_reason":"end_turn","limit":true}`
		}
		return "event: conversation\ndata: {\"conversation_id\":\"" + id + "\",\"channel\":\"cli\",\"apps\":[\"shop\",\"blog\"]}\n\n" +
			"event: details\ndata: {\"observations\":[],\"lookups\":[{\"tool\":\"list_apps\"}]}\n\n" +
			"event: delta\ndata: {\"text\":\"Blog was deployed last.\"}\n\nevent: done\ndata: " + done + "\n\n"
	}
	for _, tc := range []struct {
		name   string
		status int
		stream string
		code   int
		stderr string
	}{
		{"same conversation", 200, answer("gcv_one", false), 0, "--conversation gcv_one\n"},
		{"limit", 200, answer("gcv_one", true), 0, "--conversation gcv_one\n"},
		{"another conversation", 200, answer("gcv_two", false), 1, "interrupted or incomplete"},
		{"unknown", 404, `{"error":{"code":"GARDENER_CONVERSATION_NOT_FOUND","message":"x"}}`, 4, "Ask again without --conversation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["conversation_id"] != "gcv_one" || body["channel"] != "cli" || body["app"] != "" || len(body) != 3 {
					t.Errorf("wrong request %v", body)
				}
				if tc.status != 200 {
					w.Header().Set("Content-Type", "application/json")
				} else {
					w.Header().Set("Content-Type", "text/event-stream")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.stream)
			}))
			defer server.Close()
			var out, stderr bytes.Buffer
			code := runMaintenanceAsk(context.Background(), &out, &stderr, server.URL, "t", []string{"Which was deployed last?"}, "", "gcv_one", false, false)
			if code != tc.code || !strings.Contains(stderr.String(), tc.stderr) {
				t.Fatalf("code %d, stderr %q", code, stderr.String())
			}
			if code == 0 && out.String() != "Blog was deployed last.\n" {
				t.Fatal(out.String())
			}
			if tc.name == "limit" {
				out.Reset()
				stderr.Reset()
				if code := runMaintenanceAsk(context.Background(), &out, &stderr, server.URL, "t", []string{"Which was deployed last?"}, "", "gcv_one", true, false); code != 0 || !strings.Contains(out.String(), `"limit":true`) || !strings.Contains(out.String(), `"conversation_id":"gcv_one"`) {
					t.Fatalf("json: %d %s", code, out.String())
				}
			}
		})
	}
}
