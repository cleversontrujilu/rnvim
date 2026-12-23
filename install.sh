#!/usr/bin/env bash
# Instalador do rnvim (Linux e WSL).
#
#   curl -fsSL https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash
#   wget -qO-  https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash
#
# Instala só o que falta. Opções (com pipe: ... | bash -s -- --config):
#   --config      instala a config LazyVim do rnvim mesmo que você já tenha um LazyVim
#   --no-config   não instala config de Neovim
#   --dry-run     mostra o que seria feito, sem alterar nada
set -euo pipefail

REPO="${RNVIM_REPO:-cleversontrujilu/rnvim}"
REF="${RNVIM_REF:-main}"
NVIM_MIN=0.11.2 # exigido pelo LazyVim
NVIM_VERSION=0.11.6
GO_VERSION=1.27.5
PLUGIN_TIMEOUT="${RNVIM_PLUGIN_TIMEOUT:-180}" # segundos, por passada
BIN_DIR="$HOME/.local/bin"
TOOLS_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/rnvim-tools"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"

config_mode=auto
dry=0
src=""
tmp=""

say()  { printf '\033[1;35m==>\033[0m %s\n' "$*"; }
ok()   { printf '\033[1;32m  ✓\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m  !\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31mErro:\033[0m %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

fetch() { # url destino
  if have curl; then curl -fsSL --retry 2 -o "$2" "$1"; else wget -qO "$2" "$1"; fi
}

verify() { # sha256 arquivo
  echo "$1  $2" | sha256sum -c --status || die "checksum não confere: $(basename "$2")"
}

version_ge() { [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n1)" = "$2" ]; }

detect_arch() {
  [ "$(uname -s)" = Linux ] || die "por enquanto o rnvim só roda em Linux e WSL"
  case "$(uname -m)" in
    x86_64)
      arch=amd64 nvim_arch=x86_64 lazygit_arch=x86_64
      nvim_sha=2fc90b962327f73a78afbfb8203fd19db8db9cdf4ee5e2bef84704339add89cc
      go_sha=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91 ;;
    aarch64 | arm64)
      arch=arm64 nvim_arch=arm64 lazygit_arch=arm64
      nvim_sha=8ddc0c101846145e830b17bbca50782ca9307eee4fab539d9e2ddaf8793c06f1
      go_sha=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb ;;
    *) die "arquitetura não suportada: $(uname -m)" ;;
  esac
}

# Pacotes do sistema: só entra na lista o que ainda não existe.
install_packages() {
  local pm="" p pkgs=() sudo=()
  for p in apt-get dnf pacman; do have "$p" && { pm=$p; break; }; done

  need() { # comando apt dnf pacman
    have "$1" && { ok "$1 já instalado"; return; }
    case "$pm" in
      apt-get) read -ra p <<<"$2" ;;
      dnf)     read -ra p <<<"$3" ;;
      pacman)  read -ra p <<<"$4" ;;
      *)       p=("$1") ;;
    esac
    pkgs+=("${p[@]}")
  }
  need ssh         openssh-client       openssh-clients openssh
  need sshfs       sshfs                fuse-sshfs      sshfs
  need fusermount3 fuse3                fuse3           fuse3
  need fzf         fzf                  fzf             fzf
  need git         git                  git             git
  need curl        curl                 curl            curl
  need tar         tar                  tar             tar
  need unzip       unzip                unzip           unzip
  need rg          ripgrep              ripgrep         ripgrep
  need cc          gcc                  gcc             gcc
  # O Mason usa npm e venv para instalar os servidores LSP e formatadores.
  need npm         "nodejs npm"         "nodejs npm"    "nodejs npm"
  need python3     python3              python3         python
  if ! have fd && ! have fdfind; then need fd fd-find fd-find fd; fi
  if [ "$pm" = apt-get ] && ! python3 -c 'import ensurepip' 2>/dev/null; then pkgs+=(python3-venv); fi

  [ "${#pkgs[@]}" -gt 0 ] || return 0
  [ -n "$pm" ] || die "não reconheci o gerenciador de pacotes. Instale: ${pkgs[*]}"
  say "Instalando pacotes: ${pkgs[*]}"
  [ "$dry" = 0 ] || return 0
  if [ "$(id -u)" != 0 ]; then
    have sudo || die "preciso de sudo para instalar: ${pkgs[*]}"
    sudo=(sudo)
  fi
  # </dev/null: com "curl | bash", o stdin é este script e não pode ser consumido.
  case "$pm" in
    apt-get) "${sudo[@]}" apt-get update -qq </dev/null
             "${sudo[@]}" env DEBIAN_FRONTEND=noninteractive apt-get install -y "${pkgs[@]}" </dev/null ;;
    dnf)     "${sudo[@]}" dnf install -y "${pkgs[@]}" </dev/null ;;
    pacman)  "${sudo[@]}" pacman -S --needed --noconfirm "${pkgs[@]}" </dev/null ;;
  esac
}

nvim_version() { "$1" --version 2>/dev/null | sed -n '1s/^NVIM v\([0-9.]*\).*/\1/p'; }

install_nvim() {
  local own="$TOOLS_DIR/nvim/bin/nvim" v
  nvim=nvim
  if [ -x "$own" ]; then nvim=$own; ok "neovim $(nvim_version "$own") do rnvim já instalado"; return; fi
  v=$(have nvim && nvim_version nvim || true)
  if [ -n "$v" ] && version_ge "$v" "$NVIM_MIN"; then ok "neovim $v já instalado"; return; fi
  say "Instalando neovim $NVIM_VERSION em $TOOLS_DIR (o do sistema não é alterado)"
  nvim=$own
  [ "$dry" = 0 ] || return 0
  fetch "https://github.com/neovim/neovim/releases/download/v$NVIM_VERSION/nvim-linux-$nvim_arch.tar.gz" "$tmp/nvim.tgz"
  verify "$nvim_sha" "$tmp/nvim.tgz"
  tar -xzf "$tmp/nvim.tgz" -C "$tmp"
  mkdir -p "$TOOLS_DIR" "$BIN_DIR"
  mv "$tmp/nvim-linux-$nvim_arch" "$TOOLS_DIR/nvim"
  have nvim || ln -s "$own" "$BIN_DIR/nvim"
}

install_lazygit() {
  { have lazygit || [ -x "$BIN_DIR/lazygit" ]; } && { ok "lazygit já instalado"; return; }
  say "Instalando lazygit"
  [ "$dry" = 0 ] || return 0
  local base=https://github.com/jesseduffield/lazygit/releases/latest/download file sum
  # É um extra da config: falhar aqui não impede o rnvim de funcionar.
  if fetch "$base/checksums.txt" "$tmp/lazygit.sums" &&
    read -r sum file < <(grep -iE "lazygit_.*_linux_$lazygit_arch\.tar\.gz$" "$tmp/lazygit.sums") &&
    fetch "$base/$file" "$tmp/lazygit.tgz"; then
    verify "$sum" "$tmp/lazygit.tgz"
    tar -xzf "$tmp/lazygit.tgz" -C "$tmp" lazygit
    install -Dm755 "$tmp/lazygit" "$BIN_DIR/lazygit"
  else
    warn "não consegui baixar o lazygit; siga sem ele ou instale depois"
  fi
}

# Usa a pasta clonada quando existe; senão baixa o código do GitHub.
get_source() {
  local here=""
  [ -z "${BASH_SOURCE[0]:-}" ] || here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
  if [ -n "$here" ] && [ -f "$here/go.mod" ] && [ -d "$here/config/nvim" ]; then
    src=$here local_src=1
    return
  fi
  local_src=0
  [ "$dry" = 0 ] || return 0
  say "Baixando rnvim de github.com/$REPO"
  fetch "https://github.com/$REPO/archive/$REF.tar.gz" "$tmp/src.tgz" || die "não consegui baixar github.com/$REPO"
  mkdir "$tmp/src"
  tar -xzf "$tmp/src.tgz" -C "$tmp/src" --strip-components=1
  src=$tmp/src
}

install_rnvim() {
  local asset="rnvim-linux-$arch" base="https://github.com/$REPO/releases/latest/download" sum go
  say "Instalando rnvim em $BIN_DIR"
  [ "$dry" = 0 ] || return 0
  mkdir -p "$BIN_DIR"
  # Clone local compila o próprio código; via curl prefere o binário pronto.
  if [ "$local_src" = 0 ] && fetch "$base/checksums.txt" "$tmp/sums" 2>/dev/null && fetch "$base/$asset" "$tmp/rnvim" 2>/dev/null; then
    sum=$(awk -v f="$asset" '$2 == f {print $1}' "$tmp/sums")
    verify "$sum" "$tmp/rnvim"
  else
    install_go
    (cd "$src" && CGO_ENABLED=0 GOTOOLCHAIN=local "$go" build -trimpath -ldflags "-s -w" -o "$tmp/rnvim" .)
  fi
  install -m755 "$tmp/rnvim" "$BIN_DIR/rnvim"
  ok "$("$BIN_DIR/rnvim" version)"
}

install_go() { # define $go
  local v
  go=$TOOLS_DIR/go/bin/go
  [ ! -x "$go" ] || { ok "go do rnvim já instalado"; return; }
  if have go; then
    v=$(GOTOOLCHAIN=local go env GOVERSION | sed 's/^go//')
    if version_ge "$v" "$GO_VERSION"; then go=go; ok "go $v já instalado"; return; fi
  fi
  say "Instalando go $GO_VERSION em $TOOLS_DIR para compilar"
  fetch "https://go.dev/dl/go$GO_VERSION.linux-$arch.tar.gz" "$tmp/go.tgz"
  verify "$go_sha" "$tmp/go.tgz"
  mkdir -p "$TOOLS_DIR"
  tar -xzf "$tmp/go.tgz" -C "$TOOLS_DIR"
}

# A config vai para ~/.config/rnvim (NVIM_APPNAME): nunca toca em ~/.config/nvim.
install_config() {
  local dest="$CONFIG_HOME/rnvim"
  [ "$config_mode" != no ] || return 0
  if [ -e "$dest" ]; then ok "config do rnvim já existe em $dest (mantida)"; return; fi
  if [ "$config_mode" = auto ] && [ -f "$CONFIG_HOME/nvim/lazyvim.json" ]; then
    ok "você já tem um LazyVim: o rnvim vai usá-lo (use --config para instalar o do rnvim à parte)"
    return
  fi
  say "Instalando a config LazyVim em $dest"
  [ "$dry" = 0 ] || return 0
  mkdir -p "$CONFIG_HOME"
  cp -r "$src/config/nvim" "$dest"
  say "Baixando os plugins nas versões do lazy-lock.json"
  # A primeira passada instala e pode regravar o lock; a segunda fixa as versões originais.
  local i
  for i in 1 2; do
    cp "$src/config/nvim/lazy-lock.json" "$dest/lazy-lock.json"
    # O Neovim headless já ficou preso em testes: o limite evita travar a instalação.
    NVIM_APPNAME=rnvim timeout -k 5 "$PLUGIN_TIMEOUT" "$nvim" --headless "+Lazy! restore" +qa </dev/null >"$tmp/lazy.$i.log" 2>&1 ||
      warn "os plugins não terminaram de instalar; o Neovim tenta de novo na primeira abertura"
  done
}

main() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --config) config_mode=yes ;;
      --no-config) config_mode=no ;;
      --dry-run) dry=1 ;;
      -h | --help) echo "Uso: install.sh [--config | --no-config] [--dry-run]"; exit 0 ;;
      *) die "opção desconhecida: $1" ;;
    esac
    shift
  done
  have curl || have wget || die "instale curl ou wget"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT

  detect_arch
  install_packages
  install_nvim
  get_source
  install_rnvim
  install_config
  [ "$config_mode" = no ] || install_lazygit

  [ -e /dev/fuse ] || warn "/dev/fuse não existe: o sshfs não vai montar neste ambiente"
  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *) warn "adicione ao seu shell: export PATH=\"\$HOME/.local/bin:\$PATH\"" ;;
  esac
  if [ "$dry" = 1 ]; then say "Simulação: nada foi alterado."; else say "Pronto. Rode: rnvim"; fi
}

# Tudo em main: um download cortado no meio não executa nada.
main "$@"
