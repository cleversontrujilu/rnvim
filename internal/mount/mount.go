// Package mount monta e desmonta pastas remotas com sshfs em caminhos estáveis.
//
// Nada aqui apaga recursivamente: um erro nisso apagaria arquivos do servidor.
package mount

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ErrBusy indica que outra sessão do rnvim está usando a mesma pasta.
var ErrBusy = errors.New("essa pasta já está aberta em outra sessão do rnvim")

// Mount é uma pasta remota montada.
type Mount struct {
	Path string
	lock *os.File
}

// Base é onde ficam as montagens. O caminho é fixo para que o histórico do
// nvim e de outras ferramentas continue valendo entre sessões.
func Base() (string, error) {
	c, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	// O kernel lista o caminho real; sem isto um $HOME com symlink quebraria a comparação.
	if err := os.MkdirAll(filepath.Join(c, "rnvim-mnt"), 0o700); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(filepath.Join(c, "rnvim-mnt"))
}

var unsafe = regexp.MustCompile(`[^\p{L}\p{N}._@-]+`)

func clean(s string) string {
	s = strings.TrimLeft(unsafe.ReplaceAllString(s, "_"), ".")
	if s == "" {
		return "raiz"
	}
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

// Point calcula o ponto de montagem. O hash separa pastas de mesmo nome e
// evita que uma montagem fique dentro de outra.
func Point(base, host string, port int, dir string) string {
	key := fmt.Sprintf("%s\x00%d\x00%s", host, port, dir)
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(base, clean(host), fmt.Sprintf("%x", sum[:5]), clean(path.Base(dir)))
}

func lockFor(point string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(filepath.Dir(point), "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, ErrBusy
	}
	return f, nil
}

// Open monta host:dir. sshCommand é o ssh que reaproveita a conexão já autenticada.
func Open(host string, port int, dir, sshCommand string) (*Mount, error) {
	base, err := Base()
	if err != nil {
		return nil, err
	}
	point := Point(base, host, port, dir)
	if err := os.MkdirAll(filepath.Dir(point), 0o700); err != nil {
		return nil, err
	}
	lock, err := lockFor(point)
	if err != nil {
		return nil, err
	}
	m := &Mount{Path: point, lock: lock}
	// Com a trava na mão, uma montagem existente só pode ser sobra de uma queda.
	if mounted(point) {
		if err := unmount(point, true); err != nil {
			lock.Close()
			return nil, err
		}
	}
	if err := os.Mkdir(point, 0o700); err != nil && !os.IsExist(err) {
		lock.Close()
		return nil, err
	}
	cmd := exec.Command("sshfs", host+":"+dir, point,
		"-o", "ssh_command="+escape(sshCommand),
		"-o", "reconnect",
		"-o", "idmap=user",
		// Sem isto, um link absoluto do servidor (/etc/...) abriria o arquivo local.
		"-o", "follow_symlinks",
		"-o", "fsname="+escape("rnvim:"+host))
	// Saída em arquivo, não em pipe: o ssh filho do sshfs herda o descritor e
	// continua vivo, e um pipe faria o Run esperar até a desmontagem.
	log, err := os.CreateTemp("", "rnvim-sshfs-")
	if err != nil {
		_ = os.Remove(point)
		lock.Close()
		return nil, err
	}
	defer log.Close()
	defer os.Remove(log.Name())
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Run(); err != nil {
		out, _ := os.ReadFile(log.Name())
		_ = os.Remove(point)
		lock.Close()
		return nil, fmt.Errorf("sshfs falhou: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return m, nil
}

// O FUSE separa opções por vírgula e usa barra invertida como escape.
func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `,`, `\,`).Replace(s)
}

// Close desmonta e remove a pasta vazia.
func (m *Mount) Close() error {
	defer m.lock.Close()
	if err := unmount(m.Path, false); err != nil {
		return err
	}
	_ = os.Remove(m.Path)
	return nil
}

func unmount(point string, force bool) error {
	var last string
	// Um LSP pode demorar um instante para largar a pasta depois que o nvim sai.
	for i := 0; i < 20; i++ {
		if !mounted(point) {
			return nil
		}
		out, err := fuser("-u", point)
		if err == nil {
			continue
		}
		last = strings.TrimSpace(string(out))
		time.Sleep(250 * time.Millisecond)
	}
	if force {
		if out, err := fuser("-uz", point); err == nil {
			return nil
		} else {
			last = strings.TrimSpace(string(out))
		}
	}
	if !mounted(point) {
		return nil
	}
	return fmt.Errorf("não consegui desmontar %s (%s)\nFeche o que estiver usando a pasta e rode: rnvim clean", point, last)
}

func fuser(flag, point string) ([]byte, error) {
	bin := "fusermount3"
	if _, err := exec.LookPath(bin); err != nil {
		bin = "fusermount"
	}
	return exec.Command(bin, flag, "--", point).CombinedOutput()
}

func mounted(point string) bool {
	for _, p := range mountpoints() {
		if p == point {
			return true
		}
	}
	return false
}

func mountpoints() []string {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) > 4 {
			out = append(out, unescape(fields[4]))
		}
	}
	return out
}

var octal = regexp.MustCompile(`\\[0-7]{3}`)

func unescape(s string) string {
	return octal.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[1:], 8, 8)
		return string([]byte{byte(n)})
	})
}

// Clean desmonta sobras de sessões que caíram e preserva as que estão em uso.
func Clean() (removed, busy []string, err error) {
	base, err := Base()
	if err != nil {
		return nil, nil, err
	}
	var errs []error
	for _, p := range mountpoints() {
		if !strings.HasPrefix(p, base+"/") {
			continue
		}
		lock, lerr := lockFor(p)
		if errors.Is(lerr, ErrBusy) {
			busy = append(busy, p)
			continue
		} else if lerr != nil {
			errs = append(errs, lerr)
			continue
		}
		if uerr := unmount(p, true); uerr != nil {
			errs = append(errs, uerr)
		} else {
			_ = os.Remove(p)
			removed = append(removed, p)
		}
		lock.Close()
	}
	return removed, busy, errors.Join(errs...)
}
