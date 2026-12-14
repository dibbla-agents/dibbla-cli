package deploy

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

const cuListBody = `{"available":true,"plan":"standard","total":2,
"customer_users":[
 {"id":"u-cora","name":"Cora Customer","email":"cora@client.example","last_login_at":"2026-12-01T09:00:00Z","source":"invitation","since":"2026-11-30T09:00:00Z","apps":[{"alias":"shop","role":"user"},{"alias":"crmapp","role":"admin"}]},
 {"id":"u-sam","name":"","email":"sam@client.example","last_login_at":null,"source":"sign_up","since":"2026-12-01T09:00:00Z","apps":[{"alias":"crmapp","role":"user"}]}
],
"invitations":[{"email":"pia@client.example","invited_at":"2026-12-02T09:00:00Z","apps":[{"alias":"shop","role":"user","invitation_id":"inv-1"}]}]}`

const cuHobbyBody = `{"available":false,"plan":"hobby","customer_users":[],"invitations":[],"total":0}`

const planRefusal = `{"error":{"code":"PLAN_FEATURE_UNAVAILABLE","message":"Customer users are part of Business. Upgrade to Business to let people into your apps without making them members.","plan_feature":{"feature":"customer_users","plan":"hobby"}}}`

type call struct{ method, path, body string }

func cuServer(t *testing.T, routes map[string]string) (string, *[]call) {
	t.Helper()
	var calls []call
	srv := domainsServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.RequestURI(), string(b)})
		key := r.Method + " " + r.URL.RequestURI()
		resp, ok := routes[key]
		if !ok {
			t.Errorf("unexpected %s", key)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		status := http.StatusOK
		if strings.HasPrefix(resp, "403 ") {
			status, resp = http.StatusForbidden, strings.TrimPrefix(resp, "403 ")
		}
		if strings.HasPrefix(resp, "201 ") {
			status, resp = http.StatusCreated, strings.TrimPrefix(resp, "201 ")
		}
		if strings.HasPrefix(resp, "409 ") {
			status, resp = http.StatusConflict, strings.TrimPrefix(resp, "409 ")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	})
	return srv.URL, &calls
}

const cuPath = "/api/auth/v1/orgs/current/customer-users"

func TestCustomerUsersListShowsAppsAndInvitations(t *testing.T) {
	url, _ := cuServer(t, map[string]string{"GET " + cuPath: cuListBody})
	var out, errb bytes.Buffer
	if code := runCustomerUsersListCore(&out, &errb, url, "tok", "", false); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	s := out.String()
	for _, want := range []string{"Customer users (2)", "cora@client.example", "shop, crmapp (admin)", "signed up", "never", "pia@client.example", "Invited, not signed in yet (1)"} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
}

func TestCustomerUsersListForOneApp(t *testing.T) {
	url, _ := cuServer(t, map[string]string{"GET " + cuPath: cuListBody})
	var out, errb bytes.Buffer
	if code := runCustomerUsersListCore(&out, &errb, url, "tok", "crmapp", false); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if s := out.String(); strings.Contains(s, "pia@") || !strings.Contains(s, "sam@client.example") || !strings.Contains(s, "with 'crmapp' (2)") {
		t.Errorf("not narrowed to crm:\n%s", s)
	}
}

func TestCustomerUsersListOnHobbySaysThePlan(t *testing.T) {
	url, _ := cuServer(t, map[string]string{"GET " + cuPath: cuHobbyBody})
	var out, errb bytes.Buffer
	if code := runCustomerUsersListCore(&out, &errb, url, "tok", "", false); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if s := out.String(); !strings.Contains(s, "part of Business") || !strings.Contains(s, "dibbla upgrade") {
		t.Errorf("no plan answer:\n%s", s)
	}
}

func TestCustomerUsersInvite(t *testing.T) {
	url, calls := cuServer(t, map[string]string{"POST " + cuPath: `201 {"email":"anna@example.com","apps":[{"app":"shop","status":"pending","role":"user"},{"app":"crmapp","status":"granted","role":"user"}]}`})
	var out, errb bytes.Buffer
	if code := runCustomerUsersInviteCore(&out, &errb, url, "tok", "Anna@Example.com", []string{"shop", "crmapp"}, "", false); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if (*calls)[0].body != `{"apps":["shop","crmapp"],"email":"anna@example.com"}` {
		t.Errorf("body = %s", (*calls)[0].body)
	}
	const want = "  shop: invited — access on their first sign-in\n" +
		"  crmapp: access now (they already have an account)\n" +
		"No email was sent. Share the app links yourself.\n"
	if s := out.String(); !strings.HasSuffix(s, want) || strings.Count(s, "No email was sent.") != 1 || errb.Len() != 0 {
		t.Errorf("stdout: %q, stderr: %q", s, errb.String())
	}
}

func TestCustomerUsersInviteAlreadyInvited(t *testing.T) {
	const response = `{"email":"anna@example.com", "apps":[{"app":"shop","status":"already_invited"}]}`
	url, _ := cuServer(t, map[string]string{"POST " + cuPath: "201 " + response})
	for _, jsonOut := range []bool{false, true} {
		var out, errb bytes.Buffer
		if code := runCustomerUsersInviteCore(&out, &errb, url, "tok", "anna@example.com", []string{"shop"}, "", jsonOut); code != 0 || errb.Len() != 0 {
			t.Fatalf("json=%t, exit %d: %s", jsonOut, code, errb.String())
		}
		if jsonOut {
			if out.String() != response+"\n" {
				t.Errorf("changed JSON response: %q", out.String())
			}
			continue
		}
		const want = "  shop: already invited\nNo email was sent. Share the app link yourself.\n"
		if s := out.String(); !strings.HasSuffix(s, want) || strings.Count(s, "No email was sent.") != 1 {
			t.Errorf("output: %q", s)
		}
	}
}

func TestCustomerUsersInviteHelp(t *testing.T) {
	if !strings.Contains(customerUsersInviteCmd.Long, "Dibbla does not email app invitations. Share the app link yourself.") {
		t.Errorf("missing invitation guidance: %s", customerUsersInviteCmd.Long)
	}
}

func TestCustomerUsersInviteOnHobbyIsThePlanRefusal(t *testing.T) {
	url, _ := cuServer(t, map[string]string{"POST " + cuPath: "403 " + planRefusal})
	var out, errb bytes.Buffer
	code := runCustomerUsersInviteCore(&out, &errb, url, "tok", "a@b.example", []string{"shop"}, "", false)
	if code != 3 || !strings.Contains(errb.String(), "part of Business") || !strings.Contains(errb.String(), "dibbla upgrade") {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if out.Len() != 0 || strings.Contains(errb.String(), "Share the app") {
		t.Errorf("unexpected reminder on error: stdout %q, stderr %q", out.String(), errb.String())
	}
}

func TestCustomerUsersInviteNeedsAnApp(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runCustomerUsersInviteCore(&out, &errb, "http://unused", "tok", "a@b.example", nil, "", false); code != 5 {
		t.Fatalf("exit %d", code)
	}
	if out.Len() != 0 || strings.Contains(errb.String(), "Share the app") {
		t.Errorf("unexpected reminder on error: stdout %q, stderr %q", out.String(), errb.String())
	}
}

func TestCustomerUsersGrantUsesTheUserID(t *testing.T) {
	url, calls := cuServer(t, map[string]string{
		"GET " + cuPath:                      cuListBody,
		"PUT " + cuPath + "/u-sam/apps/shop": `{"app":"shop","status":"granted","role":"user"}`,
	})
	var out, errb bytes.Buffer
	if code := runCustomerUsersGrantCore(&out, &errb, url, "tok", "sam@client.example", "shop", ""); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if len(*calls) != 2 {
		t.Errorf("calls = %v", *calls)
	}
}

func TestCustomerUsersGrantToPendingInvites(t *testing.T) {
	url, _ := cuServer(t, map[string]string{
		"GET " + cuPath:  cuListBody,
		"POST " + cuPath: `201 {"email":"pia@client.example","apps":[{"app":"crmapp","status":"pending","role":"user"}]}`,
	})
	var out, errb bytes.Buffer
	if code := runCustomerUsersGrantCore(&out, &errb, url, "tok", "pia@client.example", "crmapp", ""); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
}

func TestCustomerUsersRevoke(t *testing.T) {
	url, _ := cuServer(t, map[string]string{
		"GET " + cuPath: cuListBody,
		"DELETE " + cuPath + "/u-cora/apps/crmapp":        `{"app":"crmapp","status":"removed"}`,
		"DELETE /api/auth/v1/apps/shop/invitations/inv-1": `{"status":"revoked"}`,
	})
	var out, errb bytes.Buffer
	if code := runCustomerUsersRevokeCore(&out, &errb, url, "tok", "cora@client.example", "crmapp"); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if code := runCustomerUsersRevokeCore(&out, &errb, url, "tok", "pia@client.example", "shop"); code != 0 {
		t.Fatalf("pending: exit %d: %s", code, errb.String())
	}
	if code := runCustomerUsersRevokeCore(&out, &errb, url, "tok", "sam@client.example", "shop"); code != 4 {
		t.Fatalf("app they do not have: exit %d", code)
	}
	if code := runCustomerUsersRevokeCore(&out, &errb, url, "tok", "nobody@client.example", "shop"); code != 4 {
		t.Fatalf("unknown: exit %d", code)
	}
}

func TestCustomerUsersRemove(t *testing.T) {
	url, _ := cuServer(t, map[string]string{
		"GET " + cuPath:                cuListBody,
		"DELETE " + cuPath + "/u-cora": `{"status":"removed","apps_removed":["shop","crmapp"]}`,
		"DELETE " + cuPath + "/invitations?email=pia%40client.example": `{"status":"withdrawn","invitations_withdrawn":1}`,
	})
	var out, errb bytes.Buffer
	if code := runCustomerUsersRemoveCore(&out, &errb, url, "tok", "cora@client.example"); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "Access removed: shop, crmapp") {
		t.Errorf("output:\n%s", out.String())
	}
	if code := runCustomerUsersRemoveCore(&out, &errb, url, "tok", "pia@client.example"); code != 0 {
		t.Fatalf("pending: exit %d: %s", code, errb.String())
	}
}

func TestAppsSignUp(t *testing.T) {
	url, calls := cuServer(t, map[string]string{
		"GET /api/auth/v1/apps/shop/sign-up":   `{"enabled":false,"available":true,"applies":true,"can_manage":true,"plan":"standard"}`,
		"PUT /api/auth/v1/apps/shop/sign-up":   `{"enabled":true,"available":true,"applies":true,"can_manage":true,"plan":"standard"}`,
		"PUT /api/auth/v1/apps/open/sign-up":   `409 {"error":{"code":"ACCESS_POLICY_NOT_INVITE_ONLY","message":"Set who can open the app to invited people and teams only before letting people sign up"}}`,
		"PUT /api/auth/v1/apps/hobapp/sign-up": "403 " + planRefusal,
	})
	var out, errb bytes.Buffer
	if code := runAppsSignUpCore(&out, &errb, url, "tok", "shop", "", false); code != 0 || !strings.Contains(out.String(), "Let people sign up on 'shop': off") {
		t.Fatalf("show: %d %s", code, out.String())
	}
	out.Reset()
	if code := runAppsSignUpCore(&out, &errb, url, "tok", "shop", "on", false); code != 0 || !strings.Contains(out.String(), ": on") {
		t.Fatalf("on: %d %s", code, out.String())
	}
	if (*calls)[1].body != `{"enabled":true}` {
		t.Errorf("body = %s", (*calls)[1].body)
	}
	errb.Reset()
	if code := runAppsSignUpCore(&out, &errb, url, "tok", "open", "on", false); code != 6 || !strings.Contains(errb.String(), "--app-users anyone_who_signs_in") || !strings.Contains(errb.String(), "--access-policy invite_only") {
		t.Fatalf("policy: %d %s", code, errb.String())
	}
	errb.Reset()
	if code := runAppsSignUpCore(&out, &errb, url, "tok", "hobapp", "on", false); code != 3 || !strings.Contains(errb.String(), "dibbla upgrade") {
		t.Fatalf("hobby: %d %s", code, errb.String())
	}
	if code := runAppsSignUpCore(&out, &errb, url, "tok", "shop", "maybe", false); code != 5 {
		t.Fatalf("bad value: %d", code)
	}
}

// DIB-2114: a backfilled customer user is named for what they are, and the
// HOW column widens for it instead of pushing APPS out of line.
func TestCustomerUsersListNamesTheBackfill(t *testing.T) {
	body := strings.Replace(cuListBody, `"source":"invitation"`, `"source":"backfill"`, 1)
	url, _ := cuServer(t, map[string]string{"GET " + cuPath: body})
	var out, errb bytes.Buffer
	if code := runCustomerUsersListCore(&out, &errb, url, "tok", "", false); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var header, cora, sam string
	for _, l := range strings.Split(out.String(), "\n") {
		switch {
		case strings.Contains(l, "EMAIL"):
			header = l
		case strings.Contains(l, "cora@"):
			cora = l
		case strings.Contains(l, "sam@"):
			sam = l
		}
	}
	if !strings.Contains(cora, "already had access") {
		t.Fatalf("cora's row: %q", cora)
	}
	at := strings.Index(header, "APPS")
	if strings.Index(cora, "shop") != at || strings.Index(sam, "crmapp") != at {
		t.Errorf("APPS out of line:\n%s\n%s\n%s", header, cora, sam)
	}
}
