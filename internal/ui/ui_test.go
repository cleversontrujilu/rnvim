package ui

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"rnvim/internal/remote"
	"rnvim/internal/sshconf"
	"rnvim/internal/state"
)

type fakeFS struct{ root string }

func (f fakeFS) List(dir string) ([]remote.Entry, error) {
	des, err := os.ReadDir(filepath.Join(f.root, dir))
	var out []remote.Entry
	for _, d := range des {
		fi, _ := d.Info()
		out = append(out, remote.Entry{Name: d.Name(), Dir: d.IsDir(), Size: fi.Size(), Info: fi})
	}
	return out, err
}
func (f fakeFS) Head(p string, _ int64) ([]byte, error) { return os.ReadFile(filepath.Join(f.root, p)) }
func (f fakeFS) Resolve(p string) (string, error) {
	if p == "~" {
		return "/", nil
	}
	if !path.IsAbs(p) {
		return "", errors.New("relativo")
	}
	return path.Clean(p), nil
}

// run aplica a mensagem e executa os comandos até a tela estabilizar.
func run(m tea.Model, msg tea.Msg) tea.Model {
	m, cmd := m.Update(msg)
	if cmd == nil {
		return m
	}
	switch out := cmd().(type) {
	case listMsg, previewMsg:
		return run(m, out)
	}
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func start(t *testing.T) browser {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o700); err != nil {
		t.Fatal(err)
	}
	for n, c := range map[string]string{"etc/app.conf": "porta=1\n\x1b]0;x\a", "etc/.env": "x", "leia.txt": "oi", "mau\x1b[2J": "x"} {
		if err := os.WriteFile(filepath.Join(root, n), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := newBrowser(fakeFS{root}, state.Load(filepath.Join(t.TempDir(), "s.json")), "srv", "/", "", "")
	return run(m, m.Init()()).(browser)
}

func TestBrowseAndEdit(t *testing.T) {
	m := run(start(t), key("enter")).(browser)
	if m.dir != "/etc" || len(m.shown) != 1 {
		t.Fatalf("dir=%s itens=%d", m.dir, len(m.shown))
	}
	if strings.ContainsAny(m.View(), "\a") || strings.Contains(m.View(), "\x1b]0") {
		t.Error("o preview deixou passar código de controle")
	}
	if got := run(m, key(".")).(browser); len(got.shown) != 2 {
		t.Error("ocultos deveriam aparecer")
	}
	if c := run(m, key("enter")).(browser).choice; c == nil || c.Path != "/etc/app.conf" || c.Dir {
		t.Errorf("escolha: %+v", c)
	}
	if c := run(m, key("a")).(browser).choice; c == nil || c.Path != "/etc" || !c.Dir {
		t.Errorf("escolha: %+v", c)
	}
	if c := run(start(t), key("e")).(browser).choice; c == nil || c.Path != "/etc" || !c.Dir {
		t.Errorf("escolha: %+v", c)
	}
	up := run(m, key("h")).(browser)
	if e, _ := up.selected(); up.dir != "/" || e.Name != "etc" {
		t.Errorf("voltar deveria focar a pasta de origem: %s %s", up.dir, e.Name)
	}
}

func TestLoadingDoesNotOpenWrongTarget(t *testing.T) {
	m := start(t)
	next, _ := m.Update(key("enter"))
	again, cmd := next.Update(key("enter"))
	if cmd != nil || again.(browser).choice != nil {
		t.Error("enter durante o carregamento deveria ser ignorado")
	}
}

func TestFailedListKeepsFolder(t *testing.T) {
	m := start(t)
	m = run(m, m.open("/nao-existe", "")()).(browser)
	if m.dir != "/" || m.status == "" || len(m.shown) == 0 {
		t.Errorf("dir=%s status=%q", m.dir, m.status)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	m := start(t)
	for _, s := range [][2]int{{120, 40}, {80, 24}, {50, 12}} {
		m = run(m, tea.WindowSizeMsg{Width: s[0], Height: s[1]}).(browser)
		if w, h := lipgloss.Size(m.View()); w > s[0] || h > s[1] {
			t.Errorf("tela %v renderizou %dx%d", s, w, h)
		}
		if s[0] >= 80 {
			for _, want := range []string{"← voltar", "e abrir pasta da direita", "a abrir pasta aberta", "q sair"} {
				if !strings.Contains(plain(m.View()), want) {
					t.Errorf("tela %v sem %q no rodapé", s, want)
				}
			}
		}
	}
}

func TestHostPicker(t *testing.T) {
	hosts := []sshconf.Host{{Alias: "web", HostName: "a.exemplo", User: "eu"}, {Alias: "db"}}
	pick := func(typed string) string {
		var m tea.Model = newHostModel(hosts)
		if typed != "" {
			m, _ = m.Update(key(typed))
		}
		m, _ = m.Update(key("enter"))
		return m.(hostModel).chosen
	}
	for typed, want := range map[string]string{"": "web", "db": "db", "root@novo": "root@novo", "eu@a.exemplo": "eu@a.exemplo", "outro": "outro"} {
		if got := pick(typed); got != want {
			t.Errorf("%q escolheu %q, esperado %q", typed, got, want)
		}
	}
}
