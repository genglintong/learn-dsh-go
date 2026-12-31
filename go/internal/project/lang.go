package project

// SDK read-card identifiers from packages/util/code-language at 841f76d.
// There is no default hint for extensionless or unrecognized names.
var readLanguages = map[string]string{
	"ts": "ts", "tsx": "tsx", "mts": "ts", "cts": "ts", "js": "js", "jsx": "jsx",
	"mjs": "js", "cjs": "js", "sh": "sh", "bash": "sh", "zsh": "sh", "fish": "fish",
	"json": "json", "jsonc": "json", "jsonl": "json", "ndjson": "json", "ipynb": "json", "csv": "csv",
	"py": "py", "pyw": "py", "pyi": "py", "rb": "rb", "rake": "rb", "gemspec": "rb",
	"go": "go", "rs": "rs", "java": "java", "c": "c", "h": "c", "cc": "cpp",
	"cpp": "cpp", "cxx": "cpp", "hh": "cpp", "hpp": "cpp", "hxx": "cpp", "cs": "cs",
	"kt": "kotlin", "kts": "kotlin", "swift": "swift", "php": "php", "yaml": "yaml", "yml": "yaml",
	"toml": "toml", "ini": "ini", "conf": "ini", "cfg": "ini", "properties": "ini", "env": "env",
	"log": "log", "diff": "diff", "patch": "diff", "http": "http", "md": "md", "markdown": "md",
	"mdx": "mdx", "rst": "rst", "tex": "tex", "sty": "tex", "cls": "tex", "bib": "bib",
	"adoc": "adoc", "html": "html", "htm": "html", "xhtml": "html", "css": "css", "scss": "scss",
	"less": "less", "sql": "sql", "xml": "xml", "xsd": "xml", "xsl": "xml", "xslt": "xml",
	"plist": "xml", "svg": "xml", "lua": "lua", "bat": "bat", "cmd": "bat", "ps1": "ps1",
	"psm1": "ps1", "psd1": "ps1", "r": "r", "jl": "jl", "dart": "dart", "scala": "scala",
	"clj": "clj", "cljs": "clj", "edn": "clj", "erl": "erl", "hrl": "erl", "ex": "ex",
	"exs": "ex", "hs": "hs", "fs": "fs", "fsi": "fs", "fsx": "fs", "vb": "vb",
	"pl": "pl", "pm": "pl", "v": "v", "sv": "sv", "svh": "sv", "graphql": "graphql",
	"gql": "graphql", "proto": "proto", "tf": "tf", "tfvars": "tfvars", "hcl": "hcl", "nix": "nix",
	"vue": "vue", "svelte": "svelte", "makefile": "make", "mk": "make", "cmake": "cmake", "gradle": "gradle",
	"groovy": "groovy",
}
