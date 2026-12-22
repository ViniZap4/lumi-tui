package theme

import "testing"

// What starting up pays: one built-in, or the folder with 200 files.
func BenchmarkResolveBuiltin(b *testing.B) {
	for b.Loop() {
		Resolve("dark", "dracula", "")
	}
}

func BenchmarkRefreshUnchanged200(b *testing.B) {
	benchFolder(b)
	for b.Loop() {
		if Refresh() {
			b.Fatal("nothing changed")
		}
	}
}

func BenchmarkFirstRead200(b *testing.B) {
	benchFolder(b)
	for b.Loop() {
		readFolder(Dir(), nil)
	}
}

func benchFolder(b *testing.B) {
	b.Setenv("HOME", b.TempDir())
	for i := range maxFiles {
		put(b, "t"+string(rune('a'+i%26))+string(rune('a'+i/26))+".yaml", file("T", "#ff7a6b"))
	}
	Resolve("dark", "tzh", "")
}
