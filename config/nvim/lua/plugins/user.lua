return {
  -- Mason: servidores LSP e formatadores para JS/TS, Bash e Python
  {
    "mason-org/mason.nvim",
    opts = function(_, opts)
      opts.ensure_installed = opts.ensure_installed or {}
      vim.list_extend(opts.ensure_installed, {
        "pyright",
        "typescript-language-server",
        "eslint-lsp",
        "prettier",
        "bash-language-server",
        "stylua",
        "shellcheck",
        "shfmt",
        "flake8",
      })
    end,
  },

  -- Tema Catppuccin (padrão: mocha)
  {
    "catppuccin/nvim",
    name = "catppuccin",
    priority = 1000,
    opts = {
      flavour = "mocha",
      background = { light = "latte", dark = "mocha" },
      transparent_background = false,
      term_colors = true,
      styles = {
        comments = {},
        conditionals = {},
        loops = {},
        functions = {},
        keywords = {},
        strings = {},
        variables = {},
        numbers = {},
        booleans = {},
        properties = {},
        types = {},
        operators = {},
      },
      integrations = {
        cmp = true,
        gitsigns = true,
        nvimtree = true,
        notify = true,
        mini = true,
        which_key = true,
        lsp_trouble = true,
        mason = true,
        render_markdown = true,
      },
    },
  },

  -- Tema Visual Studio Code Dark (Mofiqul/vscode.nvim)
  {
    "Mofiqul/vscode.nvim",
    priority = 1000,
    config = function()
      require("vscode").setup({})
    end,
  },

  -- Define o tema padrão do LazyVim
  {
    "LazyVim/LazyVim",
    opts = {
      colorscheme = "monokai-pro-classic",
    },
  },

  -- render-markdown.nvim: leitura e preview bonitos de arquivos .md
  {
    "MeanderingProgrammer/render-markdown.nvim",
    dependencies = { "nvim-treesitter/nvim-treesitter", "nvim-tree/nvim-web-devicons" },
    ft = { "markdown" },
    opts = {},
  },

  -- kdheepak/lazygit.nvim: atalho para o lazygit dentro do Neovim
  {
    "kdheepak/lazygit.nvim",
    cmd = "LazyGit",
    dependencies = { "nvim-lua/plenary.nvim" },
  },

  -- Temas extras para testar (não alteram o padrão)
  { "folke/tokyonight.nvim" },
  { "ellisonleao/gruvbox.nvim" },
  { "shaunsingh/nord.nvim" },
  { "rose-pine/neovim", name = "rose-pine" },
  { "Mofiqul/dracula.nvim" },
  { "sainnhe/everforest" },
  { "crusoexia/vim-monokai" },
}
