package bookclone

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
