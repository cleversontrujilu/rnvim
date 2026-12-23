package mount

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPoint(t *testing.T) {
	a := Point("/b", "u@h", 0, "/opt/app")
	if a != Point("/b", "u@h", 0, "/opt/app") {
		t.Error("o caminho deveria ser estável")
	}
	for _, other := range []string{
		Point("/b", "u@h", 0, "/srv/app"), Point("/b", "u@h", 22, "/opt/app"), Point("/b", "u@h", 0, "/opt"),
	} {
		if strings.HasPrefix(other+"/", a+"/") || strings.HasPrefix(a+"/", other+"/") {
			t.Errorf("%s e %s se sobrepõem", a, other)
		}
	}
	for _, dir := range []string{"/", "/..", "/a/ b\n;c", "/" + strings.Repeat("é", 300)} {
		p := Point("/b", "../../x", 0, dir)
		if !strings.HasPrefix(p, "/b/") || filepath.Clean(p) != p || len(filepath.Base(p)) > 255 {
			t.Errorf("caminho inseguro para %q: %s", dir, p)
		}
	}
}

func TestLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pasta")
	l, err := lockFor(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockFor(p); err != ErrBusy {
		t.Fatalf("esperava ErrBusy, veio %v", err)
	}
	l.Close()
	l, err = lockFor(p)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	if _, err := os.Stat(filepath.Join(filepath.Dir(p), "lock")); err != nil {
		t.Fatal(err)
	}
}

func TestEscapes(t *testing.T) {
	if got := unescape(`/a\040b\134c`); got != `/a b\c` {
		t.Errorf("unescape = %q", got)
	}
	if got := escape(`a,b\c`); got != `a\,b\\c` {
		t.Errorf("escape = %q", got)
	}
}
