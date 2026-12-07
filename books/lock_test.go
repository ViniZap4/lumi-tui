package books

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func mk(id string) Book {
	return Book{ID: id, Name: id, Kind: KindLocal, Path: "/tmp/" + id}
}

func TestUpdateConcurrentAddsBothSurvive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "books.yaml")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("book-%d", i)
			if _, err := Update(path, func(r *Registry) error { _, err := r.Add(mk(id)); return err }); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	reg, err := Load(path)
	if err != nil || len(reg.Books) != 8 {
		t.Fatalf("got %v err %v", reg, err)
	}
}

func TestStoreSaveKeepsExternalAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "books.yaml")
	if _, err := Update(path, func(r *Registry) error { _, err := r.Add(mk("a")); return err }); err != nil {
		t.Fatal(err)
	}
	st, err := LoadOrMigrate(path, "")
	if err != nil {
		t.Fatal(err)
	}
	// another process adds "ext" after our load
	if _, err := Update(path, func(r *Registry) error { _, err := r.Add(mk("ext")); return err }); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Registry.Add(mk("mine")); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	reg, _ := Load(path)
	for _, id := range []string{"a", "ext", "mine"} {
		if reg.Get(id) == nil {
			t.Fatalf("missing %s", id)
		}
	}
	if st.Registry.Get("ext") == nil {
		t.Fatal("in-memory registry not refreshed")
	}
	// removal is this process's mutation too
	st.Registry.Remove("a")
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	reg, _ = Load(path)
	if reg.Get("a") != nil || reg.Get("ext") == nil || reg.Get("mine") == nil {
		t.Fatalf("bad removal merge: %+v", reg.Books)
	}
}
