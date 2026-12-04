package books

import (
	"os"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// TestMain pins the copy to pt-BR so assertions never follow the
// developer's locale.
func TestMain(m *testing.M) {
	os.Setenv("LUMI_LANG", "pt-BR")
	i18n.Set(i18n.PtBR)
	os.Exit(m.Run())
}

func TestStateLabelsEnglish(t *testing.T) {
	i18n.Set(i18n.En)
	defer i18n.Set(i18n.PtBR)
	if StateSignIn.Label() != "sign-in needed" || StateUpToDate.Label() != "up to date" {
		t.Fatalf("labels %q %q", StateSignIn.Label(), StateUpToDate.Label())
	}
	b := Banner{Others: []string{"https://notes.friend.org"}, BoundServer: "https://lumi.work.com"}
	if b.Text() != "This book is also on notes.friend.org. It syncs through lumi.work.com." {
		t.Fatalf("banner %q", b.Text())
	}
}
