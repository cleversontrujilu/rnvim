// Package sshconf lê os apelidos do ~/.ssh/config para o menu de conexões.
// Só serve para listar: quem resolve a conexão de verdade é o ssh do sistema.
package sshconf

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// Host é um apelido declarado no ssh_config.
type Host struct {
	Alias, HostName, User, Port string
}

// Detail devolve o destino real, como "deploy@exemplo.com:2222".
func (h Host) Detail() string {
	s := h.HostName
	if s == "" {
		s = h.Alias
	}
	if h.User != "" {
		s = h.User + "@" + s
	}
	if h.Port != "" && h.Port != "22" {
		s += ":" + h.Port
	}
	return s
}

// Load lê o arquivo e seus Include. Arquivo ausente devolve lista vazia.
func Load(path string) ([]Host, error) {
	p := &parser{sshDir: filepath.Dir(path), index: map[string]int{}}
	err := p.file(path, 0)
	if os.IsNotExist(err) {
		err = nil
	}
	return p.hosts, err
}

type parser struct {
	sshDir  string
	hosts   []Host
	index   map[string]int
	current []int
}

func (p *parser) file(path string, depth int) error {
	if depth > 8 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, args := split(sc.Text())
		if key == "" || len(args) == 0 {
			continue
		}
		switch key {
		case "host":
			p.current = nil
			for _, a := range args {
				if strings.ContainsAny(a, "*?!") || strings.HasPrefix(a, "-") {
					continue
				}
				i, ok := p.index[a]
				if !ok {
					i = len(p.hosts)
					p.index[a] = i
					p.hosts = append(p.hosts, Host{Alias: a})
				}
				p.current = append(p.current, i)
			}
		case "match":
			p.current = nil
		case "include":
			saved := p.current
			for _, pat := range args {
				if rest, ok := strings.CutPrefix(pat, "~/"); ok {
					home, _ := os.UserHomeDir()
					pat = filepath.Join(home, rest)
				} else if !filepath.IsAbs(pat) {
					pat = filepath.Join(p.sshDir, pat)
				}
				files, _ := filepath.Glob(pat)
				for _, inc := range files {
					_ = p.file(inc, depth+1) // include ilegível: o ssh avisará
					p.current = saved
				}
			}
		case "hostname":
			p.set(func(h *Host) *string { return &h.HostName }, args[0])
		case "user":
			p.set(func(h *Host) *string { return &h.User }, args[0])
		case "port":
			p.set(func(h *Host) *string { return &h.Port }, args[0])
		}
	}
	return sc.Err()
}

// set segue a regra do ssh: vale o primeiro valor encontrado.
func (p *parser) set(field func(*Host) *string, v string) {
	for _, i := range p.current {
		if f := field(&p.hosts[i]); *f == "" {
			*f = v
		}
	}
}

func split(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", nil
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return "", nil
	}
	key := strings.ToLower(line[:i])
	rest := strings.TrimSpace(line[i:])
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "="))
	var args []string
	var cur strings.Builder
	quoted, has := false, false
	flush := func() {
		if has {
			args = append(args, cur.String())
		}
		cur.Reset()
		has = false
	}
	for _, r := range rest {
		switch {
		case r == '"':
			quoted, has = !quoted, true
		case !quoted && (r == ' ' || r == '\t'):
			flush()
		case !quoted && r == '#' && !has:
			return key, args
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	flush()
	return key, args
}
