package account

import (
	"net/url"
	"runtime"
	"strings"
)

// Display is how an account reads in sign-out copy (SPEC-LIVROS §8.1,
// owner decision 2026-12-11): "@user", plus the server host in
// parentheses when another account in `list` shares the username
// ("@vini (lumi.work.com)").
func Display(list []Account, server, username string) string {
	out := "@" + username
	for _, a := range list {
		if strings.EqualFold(a.Username, username) && !SameServer(a.Server, server) {
			return out + " (" + displayHost(server) + ")"
		}
	}
	return out
}

func displayHost(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Host + strings.TrimRight(u.Path, "/")
	}
	return s
}

// OnMac reports whether "sign out on this machine" also reaches Lumi.app.
// The device scope works on every OS (it ends every session of the
// account linked on this machine); only the wording changes: "neste Mac"
// on macOS, "neste computador" elsewhere. A variable so tests can pin it.
var OnMac = runtime.GOOS == "darwin"
