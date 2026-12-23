// Package state guarda favoritos e recentes. Só caminhos: nunca credenciais.
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const maxRecent = 15

// Places são os atalhos de um servidor.
type Places struct {
	Favorites []string `json:"favorites,omitempty"`
	Recent    []string `json:"recent,omitempty"`
}

// State é o conteúdo do arquivo, por servidor.
type State struct {
	Hosts map[string]*Places `json:"hosts"`
	path  string
}

// DefaultPath respeita XDG_STATE_HOME.
func DefaultPath() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "rnvim-app", "state.json")
}

// Load nunca falha: atalhos perdidos não devem impedir a conexão.
func Load(path string) *State {
	s := &State{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, s)
	}
	if s.Hosts == nil {
		s.Hosts = map[string]*Places{}
	}
	s.path = path
	return s
}

// For devolve os atalhos do servidor, criando se preciso.
func (s *State) For(host string) *Places {
	if s.Hosts[host] == nil {
		s.Hosts[host] = &Places{}
	}
	return s.Hosts[host]
}

// Visit põe o caminho no topo dos recentes.
func (s *State) Visit(host, p string) error {
	pl := s.For(host)
	pl.Recent = slices.DeleteFunc(pl.Recent, func(x string) bool { return x == p })
	pl.Recent = slices.Insert(pl.Recent, 0, p)
	if len(pl.Recent) > maxRecent {
		pl.Recent = pl.Recent[:maxRecent]
	}
	return s.save()
}

// Toggle marca ou desmarca um favorito e informa se ele ficou marcado.
func (s *State) Toggle(host, p string) (bool, error) {
	pl := s.For(host)
	if i := slices.Index(pl.Favorites, p); i >= 0 {
		pl.Favorites = slices.Delete(pl.Favorites, i, i+1)
		return false, s.save()
	}
	pl.Favorites = append(pl.Favorites, p)
	return true, s.save()
}

func (s *State) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
