package ui

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"rnvim/internal/remote"
	"rnvim/internal/state"
)

// FS é o que o navegador precisa do servidor.
type FS interface {
	List(dir string) ([]remote.Entry, error)
	Head(p string, max int64) ([]byte, error)
	Resolve(p string) (string, error)
}

// Choice é o que o usuário mandou abrir.
type Choice struct {
	Path string
	Dir  bool
}

type mode int

const (
	browsing mode = iota
	filtering
	typingPath
	places
)

type listMsg struct {
	seq     int
	dir     string
	focus   string
	entries []remote.Entry
	err     error
}

type previewMsg struct {
	path  string
	lines []string
}

type browser struct {
	fs    FS
	st    *state.State
	host  string
	dir   string
	focus string // item a selecionar quando a lista chegar

	entries, shown []remote.Entry
	cursor         int
	hidden         bool
	loading        bool
	seq            int

	mode   mode
	input  textinput.Model
	filter string
	marks  []string
	mark   int

	previewPath string
	preview     []string
	status      string

	width, height int
	choice        *Choice
}

// Browse navega a partir de dir, com o cursor em focus. Devolve nil se o usuário
// saiu ou se chegou um sinal (terminal fechado), e sempre a última pasta visitada.
func Browse(fs FS, st *state.State, host, dir, focus, status string, sig <-chan os.Signal) (*Choice, string, error) {
	m := newBrowser(fs, st, host, dir, focus, status)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithoutSignalHandler())
	done, stopped := make(chan struct{}), make(chan bool, 1)
	go func() {
		select {
		case <-sig:
			p.Kill()
			stopped <- true
		case <-done:
			stopped <- false
		}
	}()
	out, err := p.Run()
	close(done)
	if <-stopped {
		return nil, dir, nil
	}
	if err != nil {
		return nil, dir, err
	}
	b := out.(browser)
	return b.choice, b.dir, nil
}

func newBrowser(fs FS, st *state.State, host, dir, focus, status string) browser {
	return browser{fs: fs, st: st, host: host, dir: dir, focus: focus, status: status,
		loading: true, input: textinput.New(), width: 80, height: 24}
}

func (m browser) Init() tea.Cmd { return m.list(m.dir, m.focus) }

func (m browser) list(dir, focus string) tea.Cmd {
	fs, seq := m.fs, m.seq
	return func() tea.Msg {
		real, err := fs.Resolve(dir)
		if err != nil {
			return listMsg{seq: seq, dir: dir, err: err}
		}
		e, err := fs.List(real)
		return listMsg{seq: seq, dir: real, focus: focus, entries: e, err: err}
	}
}

// open começa a carregar outra pasta; a atual fica na tela até a resposta.
func (m *browser) open(dir, focus string) tea.Cmd {
	m.seq++
	m.loading, m.status = true, ""
	return m.list(dir, focus)
}

func (m browser) selected() (remote.Entry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.shown) {
		return remote.Entry{}, false
	}
	return m.shown[m.cursor], true
}

func (m *browser) refilter(focus string) {
	q := strings.ToLower(m.filter)
	m.shown, m.cursor = nil, 0
	for _, e := range m.entries {
		if !m.hidden && strings.HasPrefix(e.Name, ".") && !strings.HasPrefix(q, ".") {
			continue
		}
		if !strings.Contains(strings.ToLower(e.Name), q) {
			continue
		}
		if e.Name == focus {
			m.cursor = len(m.shown)
		}
		m.shown = append(m.shown, e)
	}
}

func (m *browser) loadPreview() tea.Cmd {
	e, ok := m.selected()
	if !ok {
		m.previewPath, m.preview = "", nil
		return nil
	}
	p := path.Join(m.dir, e.Name)
	if p == m.previewPath {
		return nil
	}
	m.previewPath, m.preview = p, []string{dimStyle.Render("carregando…")}
	fs := m.fs
	return func() tea.Msg { return previewMsg{p, render(fs, p, e)} }
}

func render(fs FS, p string, e remote.Entry) []string {
	if e.Dir {
		list, err := fs.List(p)
		if err != nil {
			return []string{warnStyle.Render(safe(err.Error()))}
		}
		out := []string{dimStyle.Render(fmt.Sprintf("%d itens", len(list)))}
		for _, x := range list[:min(len(list), 200)] {
			out = append(out, label(x))
		}
		return out
	}
	if e.Size == 0 {
		return []string{dimStyle.Render("arquivo vazio")}
	}
	b, err := fs.Head(p, 16<<10)
	if err != nil {
		return []string{warnStyle.Render(safe(err.Error()))}
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return []string{dimStyle.Render("arquivo binário")}
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		out = append(out, safe(strings.TrimSuffix(l, "\r")))
	}
	return out
}

func label(e remote.Entry) string {
	name := safe(e.Name)
	if e.Link {
		name += " ↪"
	}
	if e.Dir {
		return dirStyle.Render("▸ " + name + "/")
	}
	return "  " + name
}

func (m browser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case listMsg:
		if msg.seq != m.seq {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.status = fmt.Sprintf("%s: %v", msg.dir, msg.err)
			return m, nil
		}
		if strings.HasPrefix(msg.focus, ".") {
			m.hidden = true
		}
		m.dir, m.entries, m.filter, m.previewPath = msg.dir, msg.entries, "", ""
		m.refilter(msg.focus)
		return m, m.loadPreview()
	case previewMsg:
		if msg.path == m.previewPath {
			m.preview = msg.lines
		}
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case filtering, typingPath:
			return m.updateInput(msg)
		case places:
			return m.updatePlaces(msg)
		}
		return m.updateBrowse(msg)
	}
	return m, nil
}

func (m browser) updateBrowse(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	page := max(1, m.bodyHeight()-1)
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		if m.filter != "" {
			e, _ := m.selected()
			m.filter = ""
			m.refilter(e.Name)
			return m, m.loadPreview()
		}
		return m, nil
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "pgup", "ctrl+u":
		m.cursor -= page
	case "pgdown", "ctrl+d":
		m.cursor += page
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.shown) - 1
	case "right", "l", "enter":
		// Enquanto carrega, a tela mostra a pasta antiga: abrir agora erraria o alvo.
		e, ok := m.selected()
		if !ok || m.loading {
			return m, nil
		}
		p := path.Join(m.dir, e.Name)
		if e.Dir {
			return m, m.open(p, "")
		}
		if msg.String() != "enter" {
			return m, nil
		}
		if !e.Info.Mode().IsRegular() {
			m.status = "só dá para editar arquivos comuns"
			return m, nil
		}
		m.choice = &Choice{Path: p}
		return m, tea.Quit
	case "e":
		if e, ok := m.selected(); ok && e.Dir && !m.loading {
			m.choice = &Choice{Path: path.Join(m.dir, e.Name), Dir: true}
			return m, tea.Quit
		}
		m.status = "selecione uma pasta, ou use a para abrir a pasta aberta"
		return m, nil
	case "a":
		if m.loading {
			return m, nil
		}
		m.choice = &Choice{Path: m.dir, Dir: true}
		return m, tea.Quit
	case "left", "h", "backspace":
		if m.dir == "/" || m.loading {
			return m, nil
		}
		return m, m.open(path.Dir(m.dir), path.Base(m.dir))
	case "~":
		return m, m.open("~", "")
	case "r":
		e, _ := m.selected()
		return m, m.open(m.dir, e.Name)
	case ".":
		e, _ := m.selected()
		m.hidden = !m.hidden
		m.refilter(e.Name)
	case "/":
		m.mode, m.input = filtering, prompt("/", m.filter)
		return m, textinput.Blink
	case ":":
		m.mode, m.input = typingPath, prompt("Ir para › ", m.dir)
		return m, textinput.Blink
	case "f":
		on, err := m.st.Toggle(m.host, m.dir)
		m.status = "pasta removida dos favoritos"
		if on {
			m.status = "★ pasta adicionada aos favoritos"
		}
		if err != nil {
			m.status = err.Error()
		}
		return m, nil
	case "tab":
		pl := m.st.For(m.host)
		m.marks = slices.Clone(pl.Favorites)
		for _, r := range pl.Recent {
			if !slices.Contains(m.marks, r) {
				m.marks = append(m.marks, r)
			}
		}
		if len(m.marks) == 0 {
			m.status = "ainda não há favoritos nem recentes (f marca a pasta atual)"
			return m, nil
		}
		m.mode, m.mark = places, 0
		return m, nil
	default:
		return m, nil
	}
	m.cursor = max(0, min(m.cursor, len(m.shown)-1))
	m.status = ""
	return m, m.loadPreview()
}

func prompt(label, value string) textinput.Model {
	in := textinput.New()
	in.Prompt, in.PromptStyle = label, titleStyle
	in.SetValue(value)
	in.CursorEnd()
	in.Focus()
	return in
}

func (m browser) updateInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.mode == filtering {
			m.filter = ""
			m.refilter("")
		}
		m.mode = browsing
		return m, m.loadPreview()
	case "enter":
		was := m.mode
		m.mode = browsing
		if was == typingPath {
			return m, m.open(strings.TrimSpace(m.input.Value()), "")
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == filtering && m.input.Value() != m.filter {
		m.filter = m.input.Value()
		m.refilter("")
		return m, tea.Batch(cmd, m.loadPreview())
	}
	return m, cmd
}

func (m browser) updatePlaces(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "tab", "q":
		m.mode = browsing
	case "up", "k":
		m.mark = max(0, m.mark-1)
	case "down", "j":
		m.mark = min(len(m.marks)-1, m.mark+1)
	case "enter", "right", "l":
		m.mode = browsing
		return m, m.open(m.marks[m.mark], "")
	}
	return m, nil
}

func (m browser) bodyHeight() int { return max(1, m.height-6) }

func (m browser) View() string {
	if m.width < 30 || m.height < 8 {
		return "Aumente o terminal."
	}
	h := m.bodyHeight()
	star := ""
	if slices.Contains(m.st.For(m.host).Favorites, m.dir) {
		star = warnStyle.Render(" ★")
	}
	head := fit(titleStyle.Render(" "+safe(m.host))+dimStyle.Render("  ")+safe(m.dir)+star, m.width)

	leftW, rightW := m.width-2, 0
	if m.width >= 80 {
		leftW = m.width*45/100 - 2
		rightW = m.width - leftW - 4
	}

	var left []string
	if m.mode == places {
		from, to := window(m.mark, len(m.marks), h)
		fav := len(m.st.For(m.host).Favorites)
		for i := from; i < to; i++ {
			icon := "  "
			if i < fav {
				icon = "★ "
			}
			left = append(left, row(icon+safe(m.marks[i]), "", leftW, i == m.mark))
		}
	} else {
		from, to := window(m.cursor, len(m.shown), h)
		for i := from; i < to; i++ {
			e, detail := m.shown[i], ""
			if !e.Dir {
				detail = size(e.Size)
			}
			left = append(left, row(label(e), detail, leftW, i == m.cursor))
		}
		if len(m.shown) == 0 && !m.loading {
			left = append(left, dimStyle.Render("  nada para mostrar"))
		}
	}
	body := boxStyle.Width(leftW).Height(h).Render(strings.Join(left, "\n"))
	if rightW > 0 {
		var right []string
		for _, l := range m.preview[:min(len(m.preview), h)] {
			right = append(right, fit(l, rightW))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, body,
			boxStyle.Width(rightW).Height(h).Render(strings.Join(right, "\n")))
	}

	var line string
	switch {
	case m.mode == filtering || m.mode == typingPath:
		line = m.input.View()
	case m.loading:
		line = dimStyle.Render(" carregando…")
	case m.status != "":
		line = warnStyle.Render(" " + safe(m.status))
	case m.filter != "":
		line = dimStyle.Render(" filtro: " + safe(m.filter) + " (esc limpa)")
	}
	target := "abrir pasta da direita"
	if rightW == 0 {
		target = "abrir selecionada" // terminal estreito: não há painel à direita
	}
	keys := help("enter", "entrar/editar", "←", "voltar", "e", target, "a", "abrir pasta aberta")
	more := help("/", "filtrar", ":", "ir para", ".", "ocultos", "f", "favoritar", "tab", "atalhos", "q", "sair")
	return strings.Join([]string{head, body, fit(line, m.width), fit(keys, m.width), fit(more, m.width)}, "\n")
}

func row(name, detail string, w int, selected bool) string {
	d := lipgloss.Width(detail)
	if selected {
		// Tira a cor do item para o realce valer na linha inteira.
		return selStyle.Render(pad(plain(name), w-d-1) + " " + detail)
	}
	return pad(name, w-d-1) + " " + dimStyle.Render(detail)
}
