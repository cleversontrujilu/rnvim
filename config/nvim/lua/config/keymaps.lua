-- Keymaps adicionais (carregados no evento VeryLazy do LazyVim)
local keymap = vim.keymap.set

-- Abrir lazygit (gerenciador de git no terminal)
keymap("n", "<leader>gg", "<cmd>LazyGit<cr>", { desc = "Lazygit" })

-- Ciclo por todos os temas instalados
local themes = {
  "catppuccin-mocha",
  "vscode",
  "tokyonight",
  "gruvbox",
  "nord",
  "rose-pine",
  "dracula",
  "everforest",
  "monokai-pro-classic",
}
local theme_idx = 1
keymap("n", "<leader>t", function()
  theme_idx = theme_idx % #themes + 1
  local t = themes[theme_idx]
  vim.cmd.colorscheme(t)
  print("Tema: " .. t)
end, { desc = "Alternar tema" })

-- Toggle preview de Markdown (render-markdown.nvim)
keymap("n", "<leader>m", "<cmd>RenderMarkdown toggle<cr>", { desc = "Toggle Markdown preview" })
