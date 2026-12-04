package recents

import (
	"os"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// TestMain pins the copy to pt-BR so results never follow the locale.
func TestMain(m *testing.M) {
	i18n.Set(i18n.PtBR)
	os.Exit(m.Run())
}
