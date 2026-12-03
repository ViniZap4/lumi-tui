package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Início's services over a local book: agenda.read for today + overdue,
// task.toggle on an item, daily.open.
func TestHomeServicesLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local))
	writeFiles(t, local, map[string]string{
		"semana.md": "- [ ] Pagar 📅 2026-12-02\n- [ ] Atrasada 📅 2026-11-20\n- [ ] Depois 📅 2026-12-20\n",
	})
	items, err := homeAgenda("2026-12-02", "2026-12-02")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, it := range items {
		titles = append(titles, it.Title)
		if it.Root != local || it.BookID == "" {
			t.Errorf("item without its book: %+v", it)
		}
	}
	if got := strings.Join(titles, ","); !strings.Contains(got, "Pagar") || !strings.Contains(got, "Atrasada") || strings.Contains(got, "Depois") {
		t.Fatalf("items %s", got)
	}
	for _, it := range items {
		if it.Title == "Pagar" {
			if err := homeToggle(it, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	b, _ := os.ReadFile(filepath.Join(local, "semana.md"))
	if !strings.Contains(string(b), "- [x] Pagar") {
		t.Fatalf("toggle not written: %s", b)
	}
	p, err := homeDaily(local)
	if err != nil || !strings.HasPrefix(p, local) {
		t.Fatalf("daily %q %v", p, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("daily note not created: %v", err)
	}
}
