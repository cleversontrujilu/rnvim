-- Options are automatically loaded before lazy.nvim startup
-- Default options that are always set: https://github.com/LazyVim/LazyVim/blob/main/lua/lazyvim/config/options.lua
-- Add any additional options here
-- atrasa 3 segundos no startup para ler erros (remova depois)

-- Usa fzf-lua como picker padrão do LazyVim (substitui o telescope)
vim.g.lazyvim_picker = "fzf"

-- Interface visual
vim.opt.termguicolors = true
vim.opt.winborder = "rounded"      -- bordas arredondadas nas janelas flutuantes (Neovim >= 0.10)
vim.opt.winblend = 0               -- janelas flutuantes sem transparência
vim.opt.pumblend = 0               -- menus sem transparência
