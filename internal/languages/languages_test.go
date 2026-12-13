package languages

import "testing"

func TestOf(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"", ""},
		{"main.go", "Go"},
		{"/repo/cmd/vibe-rpc/main.go", "Go"},
		{`C:\repo\src\App.TSX`, "TypeScript"},
		{"src/index.mjs", "JavaScript"},
		{"styles/site.SCSS", "SCSS"},
		{"lib/foo.rs", "Rust"},
		{"a/b/c.mm", "Objective-C++"},
		{"notes.md", "Markdown"},
		{"config.yml", "YAML"},
		{"config.yaml", "YAML"},
		// Exact file names win over extensions.
		{"Dockerfile", "Dockerfile"},
		{"/repo/Makefile", "Make"},
		{"build/GNUmakefile", "Make"},
		{"CMakeLists.txt", "CMake"},
		{"other.txt", "Text"},
		{"go.mod", "Go"},
		{"go.sum", "Go"},
		{"web/package.json", "JSON"},
		{"data.json", "JSON"},
		// File names are case-sensitive.
		{"makefile", ""},
		// Dotfiles listed in the extension table match by their whole name.
		{".gitignore", "Git"},
		{"/repo/.env", "Env"},
		{".ENV", "Env"},
		// Unknown dotfiles have no language.
		{"/repo/.bashrc", ""},
		{".env.local", ""},
		// No extension or unknown extension.
		{"README", ""},
		{"archive.tar.xz", ""},
		{"trailing.", ""},
		{"dir/", ""},
	}
	for _, tc := range tests {
		if got := Of(tc.path); got != tc.want {
			t.Errorf("Of(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}
