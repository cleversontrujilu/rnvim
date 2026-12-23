// Package remote abre uma conexão mestre com o ssh do sistema e navega por SFTP nela.
// A senha, quando existe, é pedida uma única vez pelo próprio ssh: o rnvim nunca a vê.
package remote

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pkg/sftp"
)

// Conn é uma conexão autenticada com um servidor.
type Conn struct {
	Host string
	Port int

	dir, sock string
	cmd       *exec.Cmd
	sftp      *sftp.Client
}

// Entry é um item de uma pasta remota.
type Entry struct {
	Name string
	Dir  bool
	Link bool
	Size int64
	Info os.FileInfo
}

// CheckHost recusa destinos que o ssh leria como opção ou que não sejam um host.
func CheckHost(host string) error {
	if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, " \t\r\n/\x00") {
		return fmt.Errorf("servidor inválido: %q", host)
	}
	return nil
}

// Dial autentica no terminal atual e prepara o canal SFTP.
func Dial(host string, port int) (*Conn, error) {
	if err := CheckHost(host); err != nil {
		return nil, err
	}
	// O caminho do socket tem limite de ~100 bytes: /tmp mantém curto.
	dir, err := os.MkdirTemp("/tmp", "rnvim-")
	if err != nil {
		return nil, err
	}
	c := &Conn{Host: host, Port: port, dir: dir, sock: filepath.Join(dir, "s")}

	args := append(c.portArgs(), "-M", "-S", c.sock, "-f", "-N",
		// Se o rnvim cair, a conexão se encerra sozinha um minuto depois do último uso.
		"-o", "ControlPersist=60",
		"-o", "ClearAllForwardings=yes",
		"-o", "RemoteCommand=none",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"--", host)
	login := exec.Command("ssh", args...)
	login.Stdin, login.Stdout, login.Stderr = os.Stdin, os.Stderr, os.Stderr
	if err := login.Run(); err != nil {
		c.Close()
		return nil, fmt.Errorf("não consegui conectar em %s: %w", host, err)
	}

	c.cmd = exec.Command("ssh", append(c.muxArgs(), "-s", "--", host, "sftp")...)
	in, err := c.cmd.StdinPipe()
	if err != nil {
		c.Close()
		return nil, err
	}
	out, err := c.cmd.StdoutPipe()
	if err != nil {
		c.Close()
		return nil, err
	}
	if err = c.cmd.Start(); err != nil {
		c.cmd = nil
		c.Close()
		return nil, err
	}
	c.sftp, err = sftp.NewClientPipe(out, in)
	if err != nil {
		_ = c.cmd.Process.Kill()
		c.Close()
		return nil, fmt.Errorf("o servidor não aceitou SFTP: %w", err)
	}
	return c, nil
}

func (c *Conn) portArgs() []string {
	if c.Port == 0 {
		return nil
	}
	return []string{"-p", strconv.Itoa(c.Port)}
}

func (c *Conn) muxArgs() []string {
	return append(c.portArgs(), "-S", c.sock, "-o", "BatchMode=yes", "-o", "RemoteCommand=none", "-o", "RequestTTY=no")
}

// SSHCommand é o comando que o sshfs usa para aproveitar esta conexão.
func (c *Conn) SSHCommand() string {
	return "ssh " + strings.Join(c.muxArgs(), " ")
}

// Close encerra o SFTP e a conexão mestre. Pode ser chamado mais de uma vez.
func (c *Conn) Close() {
	if c.sftp != nil {
		_ = c.sftp.Close()
		c.sftp = nil
	}
	if c.cmd != nil {
		_ = c.cmd.Wait()
		c.cmd = nil
	}
	if c.dir != "" {
		if _, err := os.Stat(c.sock); err == nil {
			_ = exec.Command("ssh", "-S", c.sock, "-O", "exit", "--", c.Host).Run()
		}
		_ = os.Remove(c.sock)
		_ = os.Remove(c.dir)
		c.dir = ""
	}
}

// Resolve devolve o caminho absoluto, seguindo links. "" e "~" são a home.
func (c *Conn) Resolve(p string) (string, error) {
	if p == "" || p == "~" {
		p = "."
	} else if rest, ok := strings.CutPrefix(p, "~/"); ok {
		p = "./" + rest
	}
	return c.sftp.RealPath(p)
}

// Stat segue links.
func (c *Conn) Stat(p string) (os.FileInfo, error) { return c.sftp.Stat(p) }

// List devolve o conteúdo da pasta: primeiro pastas, depois arquivos.
func (c *Conn) List(dir string) ([]Entry, error) {
	infos, err := c.sftp.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(infos))
	for _, fi := range infos {
		e := Entry{Name: fi.Name(), Dir: fi.IsDir(), Size: fi.Size(), Info: fi}
		if fi.Mode()&os.ModeSymlink != 0 {
			e.Link = true
			if t, err := c.sftp.Stat(path.Join(dir, fi.Name())); err == nil {
				e.Dir, e.Size, e.Info = t.IsDir(), t.Size(), t
			}
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// Head lê o começo de um arquivo comum, para o preview.
func (c *Conn) Head(p string, max int64) ([]byte, error) {
	fi, err := c.sftp.Stat(p)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("não é um arquivo comum")
	}
	f, err := c.sftp.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max))
}
