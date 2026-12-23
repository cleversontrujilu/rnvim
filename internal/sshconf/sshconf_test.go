package sshconf

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config", `Include extra/*
# comentario
Host web www # dois apelidos
  HostName = web.exemplo
  User deploy
  Port 2222
Host *.interno !x
  User ninguem
Host web
  User ignorado
Match user root
  HostName errado
`)
	if err := os.Mkdir(filepath.Join(dir, "extra"), 0o700); err != nil {
		t.Fatal(err)
	}
	write("extra/a", "host \"db\"\n hostname db.exemplo\n")

	got, err := Load(filepath.Join(dir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"db": "db.exemplo", "web": "deploy@web.exemplo:2222", "www": "deploy@web.exemplo:2222"}
	if len(got) != len(want) {
		t.Fatalf("hosts: %+v", got)
	}
	for _, h := range got {
		if h.Detail() != want[h.Alias] {
			t.Errorf("%s = %q, esperado %q", h.Alias, h.Detail(), want[h.Alias])
		}
	}
}

func TestLoadMissing(t *testing.T) {
	if h, err := Load(filepath.Join(t.TempDir(), "nada")); err != nil || len(h) != 0 {
		t.Fatalf("%v %v", h, err)
	}
}
