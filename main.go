// rnvim navega por um servidor via SSH e edita pastas e arquivos dele no Neovim local.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"syscall"

	"rnvim/internal/mount"
	"rnvim/internal/remote"
	"rnvim/internal/sshconf"
	"rnvim/internal/state"
	"rnvim/internal/ui"
)

var version = "dev"

const usage = `rnvim: edite arquivos de um servidor no seu Neovim

Uso:
  rnvim                        escolhe a conexão do ~/.ssh/config ou digita uma
  rnvim user@host [caminho]    conecta direto; com um arquivo, já abre para editar
  rnvim -p 2222 user@host      usa outra porta
  rnvim clean                  desmonta sobras de uma sessão que caiu
  rnvim version

A senha é pedida pelo próprio ssh e não é gravada.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rnvim:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("rnvim", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.Int("p", 0, "")
	showVersion := fs.Bool("version", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Print(usage)
			return nil
		}
		return fmt.Errorf("%w\n\n%s", err, usage)
	}
	if *port < 0 || *port > 65535 {
		return fmt.Errorf("porta inválida: %d", *port)
	}
	if *showVersion || fs.Arg(0) == "version" {
		fmt.Println("rnvim", version)
		return nil
	}
	switch fs.Arg(0) {
	case "help":
		fmt.Print(usage)
		return nil
	case "clean":
		return clean()
	}
	if fs.NArg() > 2 {
		return fmt.Errorf("argumentos demais\n\n%s", usage)
	}

	nvim := findNvim()
	for _, bin := range []string{"ssh", "sshfs", nvim} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("falta instalar %s; rode o install.sh de novo", bin)
		}
	}

	host := fs.Arg(0)
	if host == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		hosts, err := sshconf.Load(filepath.Join(home, ".ssh", "config"))
		if err != nil {
			return err
		}
		if host, err = ui.PickHost(hosts); err != nil || host == "" {
			return err
		}
	}
	return session(host, *port, fs.Arg(1), nvim)
}

func session(host string, port int, start, nvim string) error {
	// Capturar (em vez de ignorar) garante que fechar o terminal ainda desmonte a pasta.
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sig)

	fmt.Fprintf(os.Stderr, "Conectando em %s…\n", host)
	conn, err := remote.Dial(host, port)
	if err != nil {
		return err
	}
	defer conn.Close()

	st := state.Load(state.DefaultPath())
	key := host
	if port != 0 {
		key = fmt.Sprintf("%s:%d", host, port)
	}

	dir, err := conn.Resolve(start)
	if err != nil {
		return fmt.Errorf("%s: %w", start, err)
	}
	fi, err := conn.Stat(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	var choice *ui.Choice
	if !fi.IsDir() {
		choice, dir = &ui.Choice{Path: dir}, path.Dir(dir)
	}

	focus, status := "", ""
	for {
		if choice == nil {
			choice, dir, err = ui.Browse(conn, st, key, dir, focus, status, sig)
			if err != nil || choice == nil {
				return err
			}
		}
		stop, err := edit(conn, *choice, nvim, sig)
		status = ""
		if err != nil {
			if stop {
				return err
			}
			status = err.Error()
		} else {
			visited := choice.Path
			if !choice.Dir {
				visited = path.Dir(visited)
			}
			_ = st.Visit(key, visited)
			status = "desmontado: " + choice.Path
		}
		if stop {
			return nil
		}
		focus = path.Base(choice.Path)
		if choice.Path == dir {
			focus = ""
		}
		choice = nil
	}
}

// edit monta, abre o nvim e desmonta. stop indica que o rnvim deve encerrar.
func edit(conn *remote.Conn, c ui.Choice, nvim string, sig <-chan os.Signal) (stop bool, err error) {
	// Resolver o link faz a edição cair no arquivo de verdade, e não trocar o link por uma cópia.
	target, err := conn.Resolve(c.Path)
	if err != nil {
		return false, err
	}
	dir, file := target, "."
	if !c.Dir {
		dir, file = path.Dir(target), "./"+path.Base(target)
	}

	fmt.Fprintf(os.Stderr, "Montando %s:%s…\n", conn.Host, dir)
	m, err := mount.Open(conn.Host, conn.Port, dir, conn.SSHCommand())
	if err != nil {
		return false, err
	}
	defer func() {
		if cerr := m.Close(); cerr != nil {
			stop, err = true, errors.Join(err, cerr)
		}
	}()

	// backupcopy=yes grava no próprio arquivo: preserva dono, permissões e hard links no servidor.
	cmd := exec.Command(nvim, "--cmd", "set backupcopy=yes", "--", file)
	cmd.Dir = m.Path
	cmd.Env = nvimEnv()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return false, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case s := <-sig:
			if s == syscall.SIGINT {
				continue // o terminal já entrega o Ctrl+C ao nvim
			}
			stop = true
			_ = cmd.Process.Signal(syscall.SIGTERM)
		case werr := <-done:
			var exit *exec.ExitError
			if werr != nil && !errors.As(werr, &exit) {
				return stop, werr
			}
			return stop, nil // :cq e afins não são erro do rnvim
		}
	}
}

func toolsDir() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "rnvim-tools")
}

// findNvim prefere RNVIM_NVIM, depois o nvim baixado pelo instalador e por fim o do PATH.
func findNvim() string {
	if v := os.Getenv("RNVIM_NVIM"); v != "" {
		return v
	}
	own := filepath.Join(toolsDir(), "nvim", "bin", "nvim")
	if _, err := os.Stat(own); err == nil {
		return own
	}
	return "nvim"
}

// nvimEnv usa a config própria do rnvim quando o instalador a criou.
func nvimEnv() []string {
	env := os.Environ()
	if os.Getenv("NVIM_APPNAME") != "" {
		return env
	}
	conf := os.Getenv("XDG_CONFIG_HOME")
	if conf == "" {
		home, _ := os.UserHomeDir()
		conf = filepath.Join(home, ".config")
	}
	if _, err := os.Stat(filepath.Join(conf, "rnvim", "init.lua")); err == nil {
		env = append(env, "NVIM_APPNAME=rnvim")
	}
	return env
}

func clean() error {
	removed, busy, err := mount.Clean()
	for _, p := range removed {
		fmt.Println("desmontado:", p)
	}
	for _, p := range busy {
		fmt.Println("em uso, mantido:", p)
	}
	if err == nil && len(removed)+len(busy) == 0 {
		fmt.Println("Nada para limpar.")
	}
	return err
}
