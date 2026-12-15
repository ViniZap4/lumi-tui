package account

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// SPEC-ENTERPRISE §8.9: the rules payload, read defensively.
func TestParseRestrictedFolders(t *testing.T) {
	cases := []struct {
		body string
		want []string
	}{
		{`{"folders":[{"id":"1","prefix":"RH/","level":"write"},{"id":"2","prefix":"RH/Salários/","level":"read"}]}`, []string{"RH", "RH/Salários"}},
		{`[{"path":"/Jurídico/"}]`, []string{"Jurídico"}},
		{`{"rules":[{"prefix":"A/","restricted":false},{"prefix":"B/","level":"none"},{"prefix":"C/","folder_level":"none"},{"prefix":"D/"}]}`, []string{"D"}},
		{`{"folders":[{"prefix":"../etc/"},{"prefix":"a//b/"},{"prefix":""},{"prefix":"ok/"},{"prefix":"ok/"}]}`, []string{"ok"}},
		{`"nonsense"`, nil},
		{`{"folders":"x"}`, nil},
	}
	for _, c := range cases {
		if got := ParseRestrictedFolders([]byte(c.body)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.body, got, c.want)
		}
	}
}

func TestListRestrictedFoldersOlderServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/vaults/new/folders" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"folders":[{"prefix":"RH/","level":"read"}]}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL)
	c.SetToken("tok")
	got, err := c.ListRestrictedFolders(context.Background(), "old")
	if err != nil || got != nil {
		t.Fatalf("older server: %v %v", got, err)
	}
	got, err = c.ListRestrictedFolders(context.Background(), "new")
	if err != nil || !reflect.DeepEqual(got, []string{"RH"}) {
		t.Fatalf("new server: %v %v", got, err)
	}
}
