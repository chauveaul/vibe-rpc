package gitinfo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeRepo makes cwd/.git with the given HEAD and config contents.
func fakeRepo(t *testing.T, name, head, config string) string {
	t.Helper()
	cwd := filepath.Join(t.TempDir(), name)
	if head != "" {
		write(t, filepath.Join(cwd, ".git", "HEAD"), head)
	}
	if config != "" {
		write(t, filepath.Join(cwd, ".git", "config"), config)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return cwd
}

func TestReadInfo(t *testing.T) {
	const core = "[core]\n\trepositoryformatversion = 0\n"
	tests := []struct {
		name       string
		head       string
		config     string
		wantBranch string
		wantGithub string
		wantRepo   string // "" means basename of cwd
	}{
		{
			name:       "branch and ssh remote",
			head:       "ref: refs/heads/main\n",
			config:     core + "[remote \"origin\"]\n\turl = git@github.com:octo/hello-world.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n",
			wantBranch: "main",
			wantGithub: "https://github.com/octo/hello-world",
			wantRepo:   "hello-world",
		},
		{
			name:       "nested branch name and https remote",
			head:       "ref: refs/heads/feature/login-form",
			config:     "[remote \"origin\"]\n  url = https://github.com/octo/site.git\n",
			wantBranch: "feature/login-form",
			wantGithub: "https://github.com/octo/site",
			wantRepo:   "site",
		},
		{
			name:       "http remote without .git and CRLF",
			head:       "ref: refs/heads/dev\r\n",
			config:     "[remote \"origin\"]\r\n\turl = http://github.com/octo/tool\r\n",
			wantBranch: "dev",
			wantGithub: "http://github.com/octo/tool",
			wantRepo:   "tool",
		},
		{
			name:       "ssh remote without .git",
			head:       "ref: refs/heads/main",
			config:     "[remote \"origin\"]\n\turl = git@github.com:octo/plain\n",
			wantBranch: "main",
			wantGithub: "https://github.com/octo/plain",
			wantRepo:   "plain",
		},
		{
			name:       "detached HEAD",
			head:       "4b825dc642cb6eb9a060e54bf8d69288fbee4904\n",
			config:     "[remote \"origin\"]\n\turl = git@github.com:octo/x.git\n",
			wantBranch: "",
			wantGithub: "https://github.com/octo/x",
			wantRepo:   "x",
		},
		{
			name:       "non-github remote keeps folder name",
			head:       "ref: refs/heads/main",
			config:     "[remote \"origin\"]\n\turl = git@gitlab.com:octo/secret.git\n",
			wantBranch: "main",
		},
		{
			name:       "only a non-origin remote",
			head:       "ref: refs/heads/main",
			config:     "[remote \"upstream\"]\n\turl = git@github.com:other/up.git\n",
			wantBranch: "main",
		},
		{
			name: "origin after another remote",
			head: "ref: refs/heads/main",
			config: "[remote \"upstream\"]\n\turl = git@github.com:other/up.git\n" +
				"[remote \"origin\"]\n\turl = git@github.com:me/fork.git\n",
			wantBranch: "main",
			wantGithub: "https://github.com/me/fork",
			wantRepo:   "fork",
		},
		{
			name: "origin without url does not borrow the next section's",
			head: "ref: refs/heads/main",
			config: "[remote \"origin\"]\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n" +
				"[remote \"upstream\"]\n\turl = git@github.com:other/up.git\n",
			wantBranch: "main",
		},
		{
			name:       "no config and no HEAD",
			wantBranch: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cwd := fakeRepo(t, "folder", tc.head, tc.config)
			got := readInfo(cwd)
			wantRepo := tc.wantRepo
			if wantRepo == "" {
				wantRepo = "folder"
			}
			if got.branch != tc.wantBranch || got.github != tc.wantGithub || got.repo != wantRepo {
				t.Fatalf("readInfo = {branch:%q github:%q repo:%q}, want {branch:%q github:%q repo:%q}",
					got.branch, got.github, got.repo, tc.wantBranch, tc.wantGithub, wantRepo)
			}
		})
	}
}

func TestNotARepo(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "plain-dir")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	if Branch(cwd) != "" || GithubURL(cwd) != "" {
		t.Fatal("expected no git info outside a repo")
	}
	if got := Repo(cwd); got != "plain-dir" {
		t.Fatalf("Repo = %q, want plain-dir", got)
	}
	if got := LastCommitSubject(cwd, 0); got != "" {
		t.Fatalf("LastCommitSubject = %q", got)
	}
}

func TestEmptyCwd(t *testing.T) {
	if Branch("") != "" || GithubURL("") != "" || Repo("") != "" || LastCommitSubject("", 10) != "" {
		t.Fatal("empty cwd must yield empty info")
	}
	if got := readInfo(""); got.repo != "" {
		t.Fatalf("readInfo(\"\").repo = %q", got.repo)
	}
}

func TestWorktreeGitFile(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main")
	write(t, filepath.Join(main, ".git", "config"), "[remote \"origin\"]\n\turl = git@github.com:octo/mono.git\n")
	write(t, filepath.Join(main, ".git", "HEAD"), "ref: refs/heads/main\n")
	wtGit := filepath.Join(main, ".git", "worktrees", "wt")
	write(t, filepath.Join(wtGit, "HEAD"), "ref: refs/heads/topic\n")
	write(t, filepath.Join(wtGit, "commondir"), "../..\n")

	// Absolute gitdir.
	abs := filepath.Join(root, "wt-abs")
	write(t, filepath.Join(abs, ".git"), "gitdir: "+wtGit+"\n")
	// Relative gitdir.
	rel := filepath.Join(root, "wt-rel")
	relPath, err := filepath.Rel(rel, wtGit)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(rel, ".git"), "gitdir: "+relPath+"\n")

	for _, cwd := range []string{abs, rel} {
		got := readInfo(cwd)
		if got.branch != "topic" {
			t.Errorf("%s: branch = %q, want topic", cwd, got.branch)
		}
		if got.github != "https://github.com/octo/mono" || got.repo != "mono" {
			t.Errorf("%s: github=%q repo=%q, want config from common dir", cwd, got.github, got.repo)
		}
	}

	// A .git file without a gitdir line is not a repo.
	bad := filepath.Join(root, "bad")
	write(t, filepath.Join(bad, ".git"), "garbage\n")
	if got := readInfo(bad); got.branch != "" || got.github != "" || got.repo != "bad" {
		t.Errorf("bad .git file: %+v", got)
	}
}

func TestLookupCaches(t *testing.T) {
	cwd := fakeRepo(t, "cached", "ref: refs/heads/one\n", "")
	if got := Branch(cwd); got != "one" {
		t.Fatalf("Branch = %q", got)
	}
	write(t, filepath.Join(cwd, ".git", "HEAD"), "ref: refs/heads/two\n")
	if got := Branch(cwd); got != "one" {
		t.Fatalf("Branch after change = %q, want cached value one", got)
	}
}

func TestLastCommitSubject(t *testing.T) {
	tests := []struct {
		name    string
		editmsg string
		logHEAD string
		maxLen  int
		want    string
	}{
		{
			name:    "editmsg skips comments and blanks",
			editmsg: "\n# Please enter the commit message\n  Fix the flux capacitor  \n\nbody\n",
			want:    "Fix the flux capacitor",
		},
		{
			name:    "editmsg truncated",
			editmsg: "abcdefghij\n",
			maxLen:  4,
			want:    "abcd",
		},
		{
			name:    "editmsg only comments falls back to reflog",
			editmsg: "# nothing\n",
			logHEAD: "0000 1111 A U Thor <a@b> 1700000000 +0100\tcommit (initial): First commit\n",
			want:    "First commit",
		},
		{
			name: "reflog last line, amend prefix stripped",
			logHEAD: "0000 1111 A <a@b> 1 +0000\tcommit (initial): one\n" +
				"1111 2222 A <a@b> 2 +0000\tcommit: two\n" +
				"2222 3333 A <a@b> 3 +0000\tcommit (amend): three amended\n",
			want: "three amended",
		},
		{
			name:    "reflog non-commit entry kept verbatim",
			logHEAD: "1111 2222 A <a@b> 2 +0000\tcheckout: moving from main to dev\n",
			want:    "checkout: moving from main to dev",
		},
		{
			name:    "reflog truncated",
			logHEAD: "1111 2222 A <a@b> 2 +0000\tcommit: 0123456789\n",
			maxLen:  5,
			want:    "01234",
		},
		{
			name:    "reflog line without tab",
			logHEAD: "garbage\n",
			want:    "",
		},
		{
			name: "nothing",
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cwd := fakeRepo(t, "repo", "ref: refs/heads/main\n", "")
			if tc.editmsg != "" {
				write(t, filepath.Join(cwd, ".git", "COMMIT_EDITMSG"), tc.editmsg)
			}
			if tc.logHEAD != "" {
				write(t, filepath.Join(cwd, ".git", "logs", "HEAD"), tc.logHEAD)
			}
			if got := LastCommitSubject(cwd, tc.maxLen); got != tc.want {
				t.Fatalf("LastCommitSubject = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLastCommitSubjectDefaultMaxLen(t *testing.T) {
	cwd := fakeRepo(t, "repo", "ref: refs/heads/main\n", "")
	write(t, filepath.Join(cwd, ".git", "COMMIT_EDITMSG"), strings.Repeat("x", 200)+"\n")
	if got := LastCommitSubject(cwd, 0); len(got) != 80 {
		t.Fatalf("len = %d, want 80", len(got))
	}
	if got := LastCommitSubject(cwd, -3); len(got) != 80 {
		t.Fatalf("len = %d, want 80", len(got))
	}
}

// TestRealGitRepo drives the parser with a repository made by git itself,
// covering a normal branch and a detached HEAD.
func TestRealGitRepo(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	cwd := filepath.Join(t.TempDir(), "real-repo")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = cwd
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("symbolic-ref", "HEAD", "refs/heads/trunk")
	git("remote", "add", "origin", "git@github.com:octo/real-repo.git")
	write(t, filepath.Join(cwd, "a.txt"), "a")
	git("add", "a.txt")
	git("commit", "-q", "-m", "Initial import")

	info := readInfo(cwd)
	if info.branch != "trunk" || info.github != "https://github.com/octo/real-repo" || info.repo != "real-repo" {
		t.Fatalf("readInfo = %+v", info)
	}
	if got := LastCommitSubject(cwd, 0); got != "Initial import" {
		t.Fatalf("LastCommitSubject = %q", got)
	}

	git("checkout", "-q", "--detach")
	if got := readInfo(cwd).branch; got != "" {
		t.Fatalf("detached HEAD branch = %q, want empty", got)
	}
}

func TestLastCommitSubjectTruncationKeepsUTF8(t *testing.T) {
	cwd := fakeRepo(t, "repo", "ref: refs/heads/main\n", "")
	write(t, filepath.Join(cwd, ".git", "COMMIT_EDITMSG"), "Größenänderung\n")
	// "Gr" + "ö" (2 bytes): a 3-byte cut lands inside "ö".
	if got := LastCommitSubject(cwd, 3); got != "Gr" {
		t.Fatalf("LastCommitSubject(3) = %q, want %q", got, "Gr")
	}
	if got := LastCommitSubject(cwd, 4); got != "Grö" {
		t.Fatalf("LastCommitSubject(4) = %q, want %q", got, "Grö")
	}

	write(t, filepath.Join(cwd, ".git", "COMMIT_EDITMSG"), "# only comments\n")
	write(t, filepath.Join(cwd, ".git", "logs", "HEAD"), "1 2 A <a@b> 1 +0000\tcommit: 🚀 launch\n")
	got := LastCommitSubject(cwd, 2)
	if !utf8.ValidString(got) || got != "" {
		t.Fatalf("LastCommitSubject(2) = %q, want empty (emoji is 4 bytes)", got)
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"abc", 5, "abc"},
		{"abc", 3, "abc"},
		{"abc", 2, "ab"},
		{"日本語", 3, "日"},
		{"日本語", 5, "日"},
		{"日本語", 6, "日本"},
		{"日本語", 0, ""},
	}
	for _, tc := range tests {
		if got := truncate(tc.in, tc.max); got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
}
