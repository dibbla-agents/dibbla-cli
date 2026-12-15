package deploy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/db"
)

const sharePath = "/api/deploy/databases/shop/share"

func sharedDoc() map[string]any {
	return map[string]any{
		"database": "shop", "shared": true,
		"tables": []any{
			map[string]any{"name": "orders", "shared": true, "description": "One row per order"},
			map[string]any{"name": "customers", "shared": true},
			map[string]any{"name": "salaries", "shared": false},
		},
		"instructions": "Orders of the web shop.",
		"users": map[string]any{
			"choice": "teams_and_people",
			"people": []any{map[string]any{"name": "Ana", "email": "ana@example.com"}},
			"teams":  []any{map[string]any{"name": "Sales"}},
		},
	}
}

func notSharedDoc() map[string]any {
	return map[string]any{
		"database": "shop", "shared": false,
		"tables": []any{
			map[string]any{"name": "orders", "shared": false},
			map[string]any{"name": "salaries", "shared": false},
		},
	}
}

func noConfirm(string) (bool, error) { panic("confirm must not be asked") }

// captureBody records the decoded PUT body, refusing unknown fields the way
// deploy-api does.
func captureBody(t *testing.T, into *db.ShareRequest, raw *map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(into); err != nil {
			t.Errorf("PUT body refused: %v (%s)", err, b)
		}
		if raw != nil {
			_ = json.Unmarshal(b, raw)
		}
		writeJSON(w, http.StatusOK, sharedDoc())
	}
}

func TestParseShareUsers(t *testing.T) {
	cases := []struct {
		name    string
		in      []string
		want    *db.ShareUsers
		wantErr string
	}{
		{"none", nil, nil, ""},
		{"org", []string{"org"}, &db.ShareUsers{Choice: db.ShareUsersEveryone}, ""},
		{"teams and people", []string{"team:Sales", "user:ana@example.com", "team:Ops"},
			&db.ShareUsers{Choice: db.ShareUsersTeamsAndPeople, Teams: []string{"Sales", "Ops"}, People: []string{"ana@example.com"}}, ""},
		{"org with a team", []string{"org", "team:Sales"}, nil, "cannot be combined"},
		{"unknown", []string{"everyone"}, nil, "is not org"},
		{"empty team", []string{"team:"}, nil, "needs a team name"},
		{"bad email", []string{"user:ana"}, nil, "needs an email"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseShareUsers(tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(tc.want)
			if string(gj) != string(wj) {
				t.Fatalf("got %s, want %s", gj, wj)
			}
		})
	}
}

func TestDbShareChangeSendsTheFlagsAsTheBody(t *testing.T) {
	var got db.ShareRequest
	var raw map[string]any
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"PUT " + sharePath: captureBody(t, &got, &raw),
	})
	o := shareOptions{
		Tables: []string{"orders", "customers"}, TablesSet: true,
		Users:        []string{"team:Sales", "user:ana@example.com"},
		Instructions: "Orders of the web shop.", InstructionsSet: true,
		TableDescriptions: []string{"orders=One row per order, a=b"},
	}
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", o, noConfirm); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if api.hit("GET "+sharePath) != 0 {
		t.Error("--tables was given; the share must not be read first")
	}
	if strings.Join(got.Tables, ",") != "orders,customers" {
		t.Errorf("tables = %v", got.Tables)
	}
	if got.Instructions == nil || *got.Instructions != "Orders of the web shop." {
		t.Errorf("instructions = %v", got.Instructions)
	}
	if got.TableDescriptions["orders"] != "One row per order, a=b" {
		t.Errorf("table_descriptions = %v", got.TableDescriptions)
	}
	if got.Users == nil || got.Users.Choice != "teams_and_people" ||
		strings.Join(got.Users.Teams, ",") != "Sales" || strings.Join(got.Users.People, ",") != "ana@example.com" {
		t.Errorf("users = %+v", got.Users)
	}
	if !strings.Contains(stdout.String(), "Shared database saved") || !strings.Contains(stdout.String(), "Teams and people") {
		t.Errorf("output: %s", stdout.String())
	}
}

func TestDbShareLeavesOutWhatIsNotGiven(t *testing.T) {
	var raw map[string]any
	var got db.ShareRequest
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, sharedDoc()) },
		"PUT " + sharePath: captureBody(t, &got, &raw),
	})
	o := shareOptions{Users: []string{"org"}}
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", o, noConfirm); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if api.hit("GET "+sharePath) != 1 {
		t.Error("without --tables the shared tables must be read first")
	}
	if strings.Join(got.Tables, ",") != "orders,customers" {
		t.Errorf("tables = %v, want the currently shared ones", got.Tables)
	}
	for _, k := range []string{"instructions", "table_descriptions"} {
		if _, ok := raw[k]; ok {
			t.Errorf("%s was sent though no flag set it: %v", k, raw)
		}
	}
	if got.Users == nil || got.Users.Choice != "everyone_in_the_organization" {
		t.Errorf("users = %+v", got.Users)
	}
}

func TestDbShareEmptyInstructionsAreSentToClearThem(t *testing.T) {
	var raw map[string]any
	var got db.ShareRequest
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"PUT " + sharePath: captureBody(t, &got, &raw),
	})
	o := shareOptions{Tables: []string{"orders"}, TablesSet: true, InstructionsSet: true}
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", o, noConfirm); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if v, ok := raw["instructions"]; !ok || v != "" {
		t.Errorf("instructions = %v (present %v), want an explicit empty string", v, ok)
	}
	if _, ok := raw["users"]; ok {
		t.Errorf("users sent without --users: %v", raw)
	}
}

func TestDbShareRefusesLocallyWithoutARequest(t *testing.T) {
	cases := []struct {
		name string
		o    shareOptions
		want string
	}{
		{"instructions too long", shareOptions{Tables: []string{"orders"}, TablesSet: true,
			Instructions: strings.Repeat("é", 1001), InstructionsSet: true}, "1001 characters; the limit is 1000"},
		{"description too long", shareOptions{Tables: []string{"orders"}, TablesSet: true,
			TableDescriptions: []string{"orders=" + strings.Repeat("x", 1001)}}, "the limit is 1000"},
		{"bad description", shareOptions{Tables: []string{"orders"}, TablesSet: true,
			TableDescriptions: []string{"orders"}}, "must be table=text"},
		{"empty tables", shareOptions{Tables: []string{" "}, TablesSet: true}, "at least one table"},
		{"off with changes", shareOptions{Off: true, Yes: true, Tables: []string{"orders"}, TablesSet: true}, "cannot be combined"},
		{"bad users", shareOptions{Users: []string{"everyone"}}, "is not org"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeChecksAPI(t, map[string]http.HandlerFunc{})
			var stdout, stderr bytes.Buffer
			code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", tc.o, noConfirm)
			if code != 5 {
				t.Errorf("exit %d, want 5", code)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("stderr %q does not say %q", stderr.String(), tc.want)
			}
			if n := api.total(); n != 0 {
				t.Errorf("%d request(s) made; a local refusal makes none", n)
			}
		})
	}
}

func TestDbShareNotSharedWithoutTablesAsksForThem(t *testing.T) {
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, notSharedDoc()) },
	})
	var stdout, stderr bytes.Buffer
	code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{Instructions: "x", InstructionsSet: true}, noConfirm)
	if code != 5 || !strings.Contains(stderr.String(), "--tables") {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if api.hit("PUT "+sharePath) != 0 {
		t.Error("nothing to share, yet a PUT was sent")
	}
}

func TestDbShareShow(t *testing.T) {
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, sharedDoc()) },
	})
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{}, noConfirm); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"Database shop is a Shared database (read-only).",
		"Users:\n  Teams and people\n    team Sales\n    Ana <ana@example.com>\n    and the organization's owners and admins, always",
		"[x] orders — One row per order",
		"[x] customers",
		"[ ] salaries",
		"A table created later is not shared until you add it with --tables; it is shown as new until you add it or keep the share as it is with --keep.",
		"Instructions:\n  Orders of the web shop.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "data source") {
		t.Errorf("a Shared database is not a data source:\n%s", out)
	}
}

func TestDbShareShowEveryoneAndNotShared(t *testing.T) {
	doc := sharedDoc()
	doc["users"] = map[string]any{"choice": "everyone_in_the_organization", "people": []any{}, "teams": []any{}}
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath:                      func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, doc) },
		"GET /api/deploy/databases/other/share": func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, notSharedDoc()) },
	})
	var stdout, stderr bytes.Buffer
	runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{}, noConfirm)
	if !strings.Contains(stdout.String(), "Users:\n  Everyone in the organization\n") {
		t.Errorf("output:\n%s", stdout.String())
	}
	stdout.Reset()
	runDbShareCore(&stdout, &stderr, api.url(), "tok", "other", shareOptions{}, noConfirm)
	if !strings.Contains(stdout.String(), "is not shared") || !strings.Contains(stdout.String(), "dibbla db share shop --tables") {
		t.Errorf("output:\n%s", stdout.String())
	}
}

func TestDbShareShowJSONIsTheServerDocument(t *testing.T) {
	doc := sharedDoc()
	doc["future_field"] = "kept"
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, doc) },
	})
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{JSON: true}, noConfirm); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || got["future_field"] != "kept" {
		t.Fatalf("not the server document (%v): %s", err, stdout.String())
	}
}

func TestDbShareOff(t *testing.T) {
	deleted := notSharedDoc()
	deleted["instructions"] = "kept"
	routes := map[string]http.HandlerFunc{
		"DELETE " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, deleted) },
	}

	t.Run("yes skips the prompt", func(t *testing.T) {
		api := newFakeChecksAPI(t, routes)
		var stdout, stderr bytes.Buffer
		if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{Off: true, Yes: true}, noConfirm); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		if api.hit("DELETE "+sharePath) != 1 || !strings.Contains(stdout.String(), "no longer shared") {
			t.Fatalf("hits %d, output %q", api.hit("DELETE "+sharePath), stdout.String())
		}
	})
	t.Run("confirmed", func(t *testing.T) {
		api := newFakeChecksAPI(t, routes)
		var asked string
		var stdout, stderr bytes.Buffer
		code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{Off: true},
			func(msg string) (bool, error) { asked = msg; return true, nil })
		if code != 0 || api.hit("DELETE "+sharePath) != 1 || !strings.Contains(asked, "Stop sharing database 'shop'") {
			t.Fatalf("exit %d, asked %q", code, asked)
		}
	})
	t.Run("declined", func(t *testing.T) {
		api := newFakeChecksAPI(t, routes)
		var stdout, stderr bytes.Buffer
		code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{Off: true},
			func(string) (bool, error) { return false, nil })
		if code != 0 || api.total() != 0 || !strings.Contains(stdout.String(), "still shared") {
			t.Fatalf("exit %d, requests %d, output %q", code, api.total(), stdout.String())
		}
	})
	t.Run("no terminal refuses", func(t *testing.T) {
		api := newFakeChecksAPI(t, routes)
		var stdout, stderr bytes.Buffer
		code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{Off: true},
			func(string) (bool, error) { return false, errors.New("EOF") })
		if code != 5 || api.total() != 0 || !strings.Contains(stderr.String(), "--yes") {
			t.Fatalf("exit %d, requests %d, stderr %q", code, api.total(), stderr.String())
		}
	})
}

func TestDbShareErrorsPrintTheServerMessage(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		code     string
		message  string
		wantExit int
		wantHint bool
	}{
		{"validation", http.StatusBadRequest, "VALIDATION_FAILED", "shop has no table nope", 5, false},
		{"not a member", http.StatusBadRequest, "NOT_A_MEMBER", "bob@example.com is not a member of the organization.", 5, false},
		{"unknown team", http.StatusBadRequest, "UNKNOWN_TEAM", "The organization has no team Nope.", 5, false},
		{"forbidden", http.StatusForbidden, "FORBIDDEN", "Only the organization's developers, admins and owners can share a database.", 3, false},
		{"not found", http.StatusNotFound, "DATABASE_NOT_FOUND", "Database not found.", 4, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
				"PUT " + sharePath: func(w http.ResponseWriter, _ *http.Request) {
					writeJSON(w, tc.status, errEnvelope(tc.code, tc.message))
				},
			})
			var stdout, stderr bytes.Buffer
			code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop",
				shareOptions{Tables: []string{"orders"}, TablesSet: true}, noConfirm)
			if code != tc.wantExit {
				t.Errorf("exit %d, want %d", code, tc.wantExit)
			}
			if !strings.Contains(stderr.String(), tc.message) {
				t.Errorf("stderr %q lacks the server's message", stderr.String())
			}
			if got := strings.Contains(stderr.String(), "dibbla db list"); got != tc.wantHint {
				t.Errorf("db list hint shown = %v, want %v", got, tc.wantHint)
			}
		})
	}
}

func newTablesDoc() map[string]any {
	doc := sharedDoc()
	doc["users"] = map[string]any{"choice": "everyone_in_the_organization", "people": []any{}, "teams": []any{}}
	doc["tables"] = []any{
		map[string]any{"name": "orders", "shared": true, "description": "One row per order",
			"columns": []any{
				map[string]any{"name": "id", "type": "integer"},
				map[string]any{"name": "total", "type": "numeric(10,2)", "description": "SEK incl. VAT"},
			}},
		map[string]any{"name": "customers", "shared": true},
		map[string]any{"name": "refunds", "shared": false, "new": true,
			"columns": []any{map[string]any{"name": "id", "type": "integer"}}},
		map[string]any{"name": "sessions", "shared": false, "new": true},
		map[string]any{"name": "salaries", "shared": false},
	}
	doc["new_tables"] = []any{"refunds", "sessions"}
	return doc
}

func TestDbShareShowNewTablesAndColumns(t *testing.T) {
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, newTablesDoc()) },
	})
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{}, noConfirm); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"Database shop is a Shared database (read-only).\n\n2 new tables, not shared: refunds, sessions\n",
		"Add them:                    dibbla db share shop --tables orders,customers,refunds,sessions\n",
		"Or keep the share as it is:  dibbla db share shop --keep\n",
		"  [x] orders — One row per order\n      id integer · total numeric(10,2) \"SEK incl. VAT\"\n",
		"  [x] customers\n  [ ] refunds  (new — not shared)\n      id integer\n",
		"  [ ] sessions  (new — not shared)\n",
		"  [ ] salaries\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "salaries  (new") {
		t.Errorf("salaries is not new:\n%s", out)
	}
}

func TestDbShareShowWithoutNewTablesHasNoOffer(t *testing.T) {
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, sharedDoc()) },
	})
	var stdout, stderr bytes.Buffer
	runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{}, noConfirm)
	if out := stdout.String(); strings.Contains(out, "new table") || strings.Contains(out, "(new") {
		t.Errorf("no new tables, yet offered:\n%s", out)
	}
}

func TestDbShareShowJSONKeepsNewTablesAndColumns(t *testing.T) {
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + sharePath: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, newTablesDoc()) },
	})
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{JSON: true}, noConfirm); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var got db.Share
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.NewTables, ",") != "refunds,sessions" || !got.Tables[2].New ||
		len(got.Tables[0].Columns) != 2 || got.Tables[0].Columns[1].Description != "SEK incl. VAT" {
		t.Fatalf("new fields lost: %s", stdout.String())
	}
}

func TestDbShareKeepSendsTheEmptyChange(t *testing.T) {
	var body []byte
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"PUT " + sharePath: func(w http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
			writeJSON(w, http.StatusOK, sharedDoc())
		},
	})
	var stdout, stderr bytes.Buffer
	if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", shareOptions{Keep: true}, noConfirm); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if strings.TrimSpace(string(body)) != "{}" {
		t.Errorf("PUT body = %s, want {}", body)
	}
	if api.hit("GET "+sharePath) != 0 {
		t.Error("--keep needs no read of the share")
	}
	out := stdout.String()
	if !strings.Contains(out, "Share kept as it is.") || !strings.Contains(out, "not offered again") ||
		!strings.Contains(out, "Database shop is a Shared database") {
		t.Errorf("output:\n%s", out)
	}
}

func TestDbShareKeepRefusesOtherFlags(t *testing.T) {
	for name, o := range map[string]shareOptions{
		"with off":    {Keep: true, Off: true, Yes: true},
		"with tables": {Keep: true, Tables: []string{"orders"}, TablesSet: true},
		"with users":  {Keep: true, Users: []string{"org"}},
	} {
		t.Run(name, func(t *testing.T) {
			api := newFakeChecksAPI(t, map[string]http.HandlerFunc{})
			var stdout, stderr bytes.Buffer
			if code := runDbShareCore(&stdout, &stderr, api.url(), "tok", "shop", o, noConfirm); code != 5 {
				t.Errorf("exit %d, want 5", code)
			}
			if !strings.Contains(stderr.String(), "--keep") || api.total() != 0 {
				t.Errorf("stderr %q, requests %d", stderr.String(), api.total())
			}
		})
	}
}
