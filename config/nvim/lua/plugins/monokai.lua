-- Tema padrão: Monokai clássico, com fundo sólido
return {
  {
    "loctvl842/monokai-pro.nvim",
    lazy = false,
    priority = 1000,
    opts = {
      filter = "classic",
      transparent_background = false,
      -- O tema deixa o caminho dos arquivos do dashboard da cor do fundo (ilegível)
      override = function()
        return {
          SnacksDashboardDir = { fg = "#919288" },
        }
      end,
    },
  },
}
