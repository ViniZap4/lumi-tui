package attachments

import "testing"

func TestValidRel(t *testing.T) {
	for _, p := range []string{"a.png", "attachments/colado 2.png", "Mídia/x.PDF"} {
		if err := ValidRel(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{"", "/a.png", "../a.png", "a/../b.png", ".lumi/a.png", "a/.x.png", "a\\b.png", "a//b.png", "a.md", "a.svg", "a\nb.png", " a.png"} {
		if ValidRel(p) == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

func TestEscapePath(t *testing.T) {
	if got := EscapePath("attachments/colado 2#?.png"); got != "attachments/colado%202%23%3F.png" {
		t.Fatalf("got %q", got)
	}
}

func TestConflictCopy(t *testing.T) {
	if !IsConflictCopy("a/x.conflict-20261202-101010.png") || IsConflictCopy("a/x.png") {
		t.Fatal("conflict copy detection")
	}
}
