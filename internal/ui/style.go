// Package ui tem as telas do rnvim: escolha de conexão e navegador de arquivos.
package ui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Cores do Monokai clássico, o tema do LazyVim que acompanha o rnvim.
var (
	pink   = lipgloss.Color("#F92672")
	green  = lipgloss.Color("#A6E22E")
	cyan   = lipgloss.Color("#66D9EF")
	yellow = lipgloss.Color("#E6DB74")
	gray   = lipgloss.Color("#919288")
	dark   = lipgloss.Color("#49483E")

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(pink)
	dirStyle   = lipgloss.NewStyle().Foreground(cyan)
	dimStyle   = lipgloss.NewStyle().Foreground(gray)
	keyStyle   = lipgloss.NewStyle().Foreground(green)
	warnStyle  = lipgloss.NewStyle().Foreground(yellow)
	selStyle   = lipgloss.NewStyle().Bold(true).Background(dark).Foreground(lipgloss.Color("#F8F8F2"))
	boxStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(dark)
)

// safe impede que nomes ou conteúdos do servidor injetem códigos no terminal.
func safe(s string) string {
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '·'
		}
		return r
	}, strings.ToValidUTF8(s, "·"))
}

func fit(s string, w int) string {
	if w < 1 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

func pad(s string, w int) string {
	s = fit(s, w)
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func size(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	f, i := float64(n)/1024, 0
	for f >= 1024 && i < 3 {
		f, i = f/1024, i+1
	}
	return fmt.Sprintf("%.1f %cB", f, "KMGT"[i])
}

func help(pairs ...string) string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, keyStyle.Render(pairs[i])+" "+dimStyle.Render(pairs[i+1]))
	}
	return strings.Join(out, "  ")
}

// window devolve o trecho visível de uma lista com o cursor sempre na tela.
func window(cursor, total, height int) (int, int) {
	if total <= height {
		return 0, total
	}
	start := min(max(0, cursor-height/2), total-height)
	return start, start + height
}

func plain(s string) string { return ansi.Strip(s) }
