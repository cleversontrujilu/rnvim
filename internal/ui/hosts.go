package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"rnvim/internal/sshconf"
)

type hostModel struct {
	all, shown    []sshconf.Host
	input         textinput.Model
	cursor        int
	width, height int
	chosen        string
}

// PickHost mostra as conexões e devolve a escolhida, ou "" se o usuário saiu.
func PickHost(hosts []sshconf.Host) (string, error) {
	m := newHostModel(hosts)
	out, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return "", err
	}
	return out.(hostModel).chosen, nil
}

func newHostModel(hosts []sshconf.Host) hostModel {
	in := textinput.New()
	in.Prompt = "Servidor › "
	in.Placeholder = "filtre a lista ou digite user@host"
	in.PromptStyle = titleStyle
	in.Focus()
	return hostModel{all: hosts, shown: hosts, input: in, width: 80, height: 24}
}

func (m hostModel) Init() tea.Cmd { return textinput.Blink }

func (m hostModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "up", "ctrl+p", "ctrl+k":
			m.cursor = max(0, m.cursor-1)
			return m, nil
		case "down", "ctrl+n", "ctrl+j":
			m.cursor = min(m.rows()-1, m.cursor+1)
			return m, nil
		case "enter":
			if m.cursor < len(m.shown) {
				m.chosen = m.shown[m.cursor].Alias
			} else {
				m.chosen = strings.TrimSpace(m.input.Value())
			}
			if m.chosen == "" {
				return m, nil
			}
			return m, tea.Quit
		}
	}
	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		m.filter()
	}
	return m, cmd
}

func (m *hostModel) filter() {
	q := strings.ToLower(strings.TrimSpace(m.input.Value()))
	m.shown, m.cursor = nil, 0
	for i, h := range m.all {
		if strings.Contains(strings.ToLower(h.Alias+" "+h.Detail()), q) {
			m.shown = append(m.shown, m.all[i])
		}
	}
	// user@host completo é uma conexão nova, a não ser que seja um apelido.
	if strings.Contains(q, "@") {
		m.cursor = len(m.shown)
	}
}

// rows conta também a linha "conectar em <texto digitado>".
func (m hostModel) rows() int {
	n := len(m.shown)
	if strings.TrimSpace(m.input.Value()) != "" {
		n++
	}
	return max(1, n)
}

func (m hostModel) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("  rnvim") + dimStyle.Render("  edite arquivos do servidor no seu Neovim") + "\n\n")
	b.WriteString(fit(m.input.View(), m.width) + "\n\n")

	typed := strings.TrimSpace(m.input.Value())
	total := len(m.shown)
	if typed != "" {
		total++
	}
	if total == 0 {
		b.WriteString(dimStyle.Render("  Nenhuma conexão no ~/.ssh/config. Digite user@host.") + "\n")
	}
	from, to := window(m.cursor, total, max(1, m.height-7))
	for i := from; i < to; i++ {
		var name, detail string
		if i < len(m.shown) {
			name, detail = safe(m.shown[i].Alias), safe(m.shown[i].Detail())
		} else {
			name, detail = "+ "+safe(typed), "conectar neste endereço"
		}
		if i == m.cursor {
			b.WriteString(selStyle.Render(pad(" ▸ "+pad(name, 26)+" "+detail, m.width-1)) + "\n")
		} else {
			b.WriteString(fit("   "+dirStyle.Render(pad(name, 26))+" "+dimStyle.Render(detail), m.width-1) + "\n")
		}
	}
	b.WriteString("\n" + fit(help("↑↓", "mover", "enter", "conectar", "esc", "sair"), m.width))
	return b.String()
}
