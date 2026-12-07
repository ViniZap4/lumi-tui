package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// spec/vectors/hints/labels.json (SPEC-NAVEGACAO §3.4): the alphabet, the
// labels for n = 1 … 196 and the prefix-free property.
func TestHintLabelVectors(t *testing.T) {
	var file struct {
		Alphabet string `json:"alphabet"`
		Max      int    `json:"max"`
		Cases    []struct {
			N      int      `json:"n"`
			Labels []string `json:"labels"`
		} `json:"cases"`
	}
	specVectorJSON(t, "hints/labels.json", &file)
	if file.Alphabet != hintAlphabet || file.Max != hintMax {
		t.Fatalf("alphabet %q max %d, vectors %q %d", hintAlphabet, hintMax, file.Alphabet, file.Max)
	}
	for _, c := range file.Cases {
		if got := hintLabels(c.N); !reflect.DeepEqual(got, c.Labels) {
			t.Errorf("n=%d: got %v, want %v", c.N, got, c.Labels)
		}
	}
	for n := 1; n <= hintMax; n++ {
		ls := hintLabels(n)
		if len(ls) != n {
			t.Fatalf("n=%d gave %d labels", n, len(ls))
		}
		for i, a := range ls {
			for j, b := range ls {
				if i != j && strings.HasPrefix(b, a) {
					t.Fatalf("n=%d: %q is a prefix of %q", n, a, b)
				}
			}
		}
	}
}

// specVectorJSON loads spec/vectors/<rel> into v, skipping when the spec
// directory is absent ($LUMI_SPEC, the submodule or the umbrella's spec/).
func specVectorJSON(t *testing.T, rel string, v any) {
	t.Helper()
	cands := []string{"../spec/vectors", "../../spec/vectors"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{filepath.Join(s, "vectors")}, cands...)
	}
	for _, c := range cands {
		data, err := os.ReadFile(filepath.Join(c, rel))
		if err != nil {
			continue
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return
	}
	t.Skip("spec/vectors/" + rel + " not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
}
