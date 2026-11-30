package demo

type LSPDemoRow struct {
	ID, Name, Lang, Exts, Status, Path, Install string
	OK, Enabled                                 bool
}

func LSPDemoRows() []LSPDemoRow {
	return []LSPDemoRow{
		{ID: "rust", Name: "rust-analyzer", Lang: "Rust", Exts: ".rs", Path: "/opt/homebrew/bin/rust-analyzer", OK: true, Enabled: true},
		{ID: "go", Name: "gopls", Lang: "Go", Exts: ".go", Path: "~/go/bin/gopls", OK: true, Enabled: true},
		{ID: "python", Name: "Pyright", Lang: "Python", Exts: ".py, .pyi", Install: "npm install -g pyright", Enabled: true},
		{ID: "ts", Name: "typescript-language-server", Lang: "TypeScript / JavaScript", Exts: ".ts, .tsx, .js", Install: "npm install -g typescript-language-server"},
		{ID: "c", Name: "clangd", Lang: "C / C++", Exts: ".c, .cpp, …", Path: "/usr/bin/clangd", OK: true, Enabled: true},
		{ID: "php", Name: "Intelephense", Lang: "PHP", Exts: ".php, .phtml", Install: "npm install -g intelephense", Enabled: true},
		{ID: "bash", Name: "bash-language-server", Lang: "Shell", Exts: ".sh, .bash, .zsh", Path: "~/.gode/lsp/bash/node_modules/.bin/bash-language-server", OK: true, Enabled: true},
		{ID: "yaml", Name: "yaml-language-server", Lang: "YAML", Exts: ".yaml, .yml", Status: "可更新", Path: "~/.gode/lsp/yaml/node_modules/.bin/yaml-language-server", OK: true, Enabled: true},
	}
}
