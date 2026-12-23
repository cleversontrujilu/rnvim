package state

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestState(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x", "state.json")
	s := Load(p)
	for i := range 20 {
		if err := s.Visit("h", fmt.Sprint("/", i)); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Visit("h", "/10")
	if on, _ := s.Toggle("h", "/etc"); !on {
		t.Fatal("deveria marcar")
	}
	pl := Load(p).For("h")
	if len(pl.Recent) != maxRecent || pl.Recent[0] != "/10" || pl.Recent[1] != "/19" || len(pl.Favorites) != 1 {
		t.Fatalf("%+v", pl)
	}
	if on, _ := s.Toggle("h", "/etc"); on {
		t.Fatal("deveria desmarcar")
	}
}
