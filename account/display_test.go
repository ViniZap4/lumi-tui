package account

import "testing"

func TestDisplay(t *testing.T) {
	list := []Account{
		{Server: "https://lumi.work.com", Username: "vini"},
		{Server: "https://notes.home.net", Username: "Vini"},
		{Server: "https://lumi.work.com", Username: "ana"},
	}
	cases := []struct{ server, user, want string }{
		{"https://lumi.work.com", "ana", "@ana"},
		{"https://lumi.work.com", "vini", "@vini (lumi.work.com)"},
		{"https://notes.home.net", "Vini", "@Vini (notes.home.net)"},
		{"https://other.org", "solo", "@solo"},
	}
	for _, c := range cases {
		if got := Display(list, c.server, c.user); got != c.want {
			t.Errorf("Display(%q, %q) = %q, want %q", c.server, c.user, got, c.want)
		}
	}
}
