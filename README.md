# rnvim

Navegue pelas pastas de um servidor remoto e edite os arquivos dele no **seu** Neovim, com LazyVim,
temas e plugins. O rnvim conecta por SSH, monta a pasta escolhida com `sshfs`, abre o Neovim e
desmonta tudo quando você sai.

## Instalação

Linux ou WSL, em x86_64 ou arm64:

```bash
curl -fsSL https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash
```

ou, com `wget`:

```bash
wget -qO- https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash
```

O instalador pula o que você já tem e pede a senha do `sudo` só se faltar algum pacote do sistema.

| O quê | Quando instala |
| --- | --- |
| `sshfs`, `fzf`, `git`, `ripgrep`, `fd`, `gcc`, `npm` e afins | se faltarem (apt, dnf ou pacman) |
| Neovim 0.11.6 | se não houver um 0.11.2 ou mais novo; o do sistema não é alterado |
| Go | só quando não há binário pronto e é preciso compilar |
| Config LazyVim deste repositório | se você ainda não tiver um LazyVim em `~/.config/nvim` |
| `lazygit` | se faltar |

A config vai para `~/.config/rnvim`, separada: seu `~/.config/nvim` nunca é alterado.

### Opções

```bash
# instala a config deste repositório mesmo que você já tenha um LazyVim
curl -fsSL https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash -s -- --config

# não instala nenhuma config de Neovim
curl -fsSL https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash -s -- --no-config

# só mostra o que seria feito
curl -fsSL https://raw.githubusercontent.com/cleversontrujilu/rnvim/main/install.sh | bash -s -- --dry-run
```

Se o comando `rnvim` não for encontrado, acrescente ao `~/.bashrc` ou `~/.zshrc`:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

Para os ícones aparecerem, use uma [Nerd Font](https://www.nerdfonts.com/) no terminal.

### A partir do código

```bash
git clone https://github.com/cleversontrujilu/rnvim.git
cd rnvim
./install.sh
```

## Uso

```bash
rnvim                              # escolhe a conexão do ~/.ssh/config ou digita uma
rnvim user@host                    # conecta direto
rnvim user@host /etc/nginx         # começa nessa pasta
rnvim user@host /etc/hosts         # abre o arquivo direto no Neovim
rnvim -p 2222 user@host            # outra porta
rnvim clean                        # desmonta sobras de uma sessão que caiu
```

1. Escolha a conexão. Se o servidor usar senha, o próprio `ssh` a pede, uma vez.
2. Navegue e abra um arquivo com `Enter`, ou uma pasta inteira com `e` (a da direita) ou `a` (a aberta).
3. Edite e salve: cada `:w` grava no servidor.
4. Saia do Neovim. A pasta é desmontada e você volta ao navegador; `q` encerra a conexão.

### Teclas do navegador

| Tecla | Ação |
| --- | --- |
| `↑` `↓` ou `k` `j` | mover |
| `Enter` | entrar na pasta ou editar o arquivo |
| `←`, `h` ou `Backspace` | voltar uma pasta |
| `e` | abrir no Neovim a pasta da direita (a selecionada) |
| `a` | abrir no Neovim a pasta aberta (a atual) |
| `/` | filtrar |
| `:` | ir para um caminho |
| `~` | ir para a home |
| `.` | mostrar ou esconder ocultos |
| `f` | favoritar a pasta atual |
| `Tab` | favoritos e recentes |
| `r` | recarregar |
| `q` | sair |

## Bom saber

- **Senhas** nunca são gravadas. O rnvim guarda só favoritos e pastas recentes, em
  `~/.local/state/rnvim-app/state.json`.
- **Permissões** são as do usuário da conexão: para editar arquivos do root, conecte com um usuário
  que possa gravar neles.
- **Pastas muito grandes** ficam lentas pela rede. Prefira montar só a subpasta que vai editar.
- **Se a rede cair**, a montagem reconecta sozinha quando o acesso é por chave. Com senha, saia e
  conecte de novo.
- O servidor precisa aceitar **SFTP**, o padrão do OpenSSH.

## Desinstalar

Com todas as sessões fechadas:

```bash
rnvim clean
rm ~/.local/bin/rnvim
rm -r ~/.local/share/rnvim-tools ~/.local/state/rnvim-app   # Neovim e Go do rnvim, atalhos
rm -r ~/.config/rnvim ~/.local/share/rnvim ~/.local/state/rnvim   # config e plugins do rnvim
```

## Desenvolvimento

```bash
go test ./...
go build -o rnvim .
```

Uma tag `major.minor.patch` (ex.: `0.1.1`) publica os binários de x86_64 e arm64 nas releases do GitHub.
