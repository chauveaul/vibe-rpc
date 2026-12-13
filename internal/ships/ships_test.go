package ships

import "testing"

func TestClassify(t *testing.T) {
	tests := []struct {
		cmd  string
		want string
	}{
		{"", ""},
		{"ls -la", ""},
		{"git status", ""},
		{"git log --oneline", ""},
		{"git commit -m 'fix things'", "commit"},
		{"git push", "push"},
		{"git push origin main", "push"},
		{"GIT PUSH", "push"},
		{"/usr/bin/git commit -am wip", "commit"},
		{"sudo git push", "push"},
		{"time git push", "push"},
		{"GIT_TRACE=1 FOO=bar git push", "push"},
		{"git -C ../repo commit -m x", "commit"},
		{"git -c user.name=x commit -m x", "commit"},
		{"git --no-pager push", "push"},
		// -C consumes its argument, so "push" there is a path, not the verb.
		{"git -C push status", ""},
		// Push outranks commit when both run.
		{"git commit -m x && git push", "push"},
		{"git add . ; git commit -m x", "commit"},
		{"git commit -m x | tee log", "commit"},
		{"git commit -m x\ngit push", "push"},
		// Quoted text is ignored.
		{`echo "git push"`, ""},
		{"echo 'git push'", ""},
		{`git commit -m "don't git push yet"`, "commit"},
		{`git commit -m "escaped \" quote; git push"`, "commit"},
		// gh.
		{"gh pr create --fill", "pr"},
		{"gh issue create -t bug", "issue"},
		{"gh release create v1.0.0", "tag"},
		{"gh -R owner/repo pr create", "pr"},
		{"gh --repo owner/repo issue create", "issue"},
		{"gh pr list", ""},
		{"gh pr", ""},
		{"gh pr create && git push", "push"},
		{"gh pr create ; gh issue create", "pr"},
		{"gh issue create ; gh release create v1", "issue"},
		// Not git or gh.
		{"github push", ""},
		{"legit push", ""},
	}
	for _, tc := range tests {
		if got := Classify(tc.cmd); got != tc.want {
			t.Errorf("Classify(%q) = %q, want %q", tc.cmd, got, tc.want)
		}
	}
}
