package accountpaused

import (
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	const link = "https://id.test/account-paused?org=o1"
	for name, c := range map[string]struct {
		body string
		want bool
	}{
		"nested":        {`{"error":{"code":"ACCOUNT_PAUSED","message":"Dibbla has paused this organization's account. See why, and appeal: ` + link + `"}}`, true},
		"top level":     {`{"code":"ACCOUNT_PAUSED","message":"Paused: ` + link + `","error":"paused"}`, true},
		"another 403":   {`{"error":{"code":"ROLE_FORBIDDEN","message":"no"}}`, false},
		"plain string":  {`{"error":"forbidden"}`, false},
		"not an object": {`nope`, false},
	} {
		msg, ok := Explain([]byte(c.body))
		if ok != c.want || (ok && (!strings.Contains(msg, link) || !strings.Contains(msg, "Nothing has been deleted"))) {
			t.Errorf("%s: ok=%v msg=%q", name, ok, msg)
		}
	}
	if m := Message(""); !strings.Contains(m, "on the web") {
		t.Errorf("without a server sentence: %q", m)
	}
	if once := Message("x"); Message(once) != once {
		t.Error("said twice")
	}
}
