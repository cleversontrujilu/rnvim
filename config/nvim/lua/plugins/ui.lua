return {
  ---------------------------------------------------------------------------
  -- lualine: barra inferior no estilo "pílula"
  -- Separadores arredondados   (exigem Nerd Font no terminal)
  ---------------------------------------------------------------------------
  {
    "nvim-lualine/lualine.nvim",
    opts = function(_, opts)
      local options = opts.options or {}
      options.section_separators = { left = "", right = "" }
      options.component_separators = { left = "", right = "" }
      options.theme = options.theme or "auto"
      opts.options = options
      return opts
    end,
  },
}
