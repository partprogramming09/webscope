package fsx

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestSourceFilesKeepsTheExtensionsAsked(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a.ts", "b.py", "c.php", "d.txt", "sub/e.ts"} {
		write(t, root, f, "x")
	}
	cases := []struct {
		exts []string
		want []string
	}{
		{[]string{".ts"}, []string{"a.ts", "sub/e.ts"}},
		{[]string{".ts", ".py"}, []string{"a.ts", "b.py", "sub/e.ts"}},
		{[]string{".php"}, []string{"c.php"}},
		{nil, nil},
	}
	for _, c := range cases {
		files, real, err := SourceFiles(root, c.exts)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			rel, _ := filepath.Rel(real, f)
			got = append(got, filepath.ToSlash(rel))
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.exts, got, c.want)
		}
	}
}

func TestSkipDirsLeavesOutBuildOutputAndEnvironments(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{".venv", "venv", "__pycache__", "obj", "target", "dist", ".next", ".nuxt", "build", "vendor"} {
		write(t, root, d+"/x.js", "x")
	}
	write(t, root, "src/ok.js", "x")
	files, real, err := SourceFiles(root, []string{".js"})
	if err != nil {
		t.Fatal(err)
	}
	if rel, _ := filepath.Rel(real, files[0]); len(files) != 1 || filepath.ToSlash(rel) != "src/ok.js" {
		t.Fatalf("got %v", files)
	}
}

func TestSourceFilesKeepsPascalCaseModulesNamedLikeBuildDirs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/Modules/Target/C.php", "x")
	write(t, root, "app/Modules/Build/C.php", "x")
	files, _, err := PHPFiles(root)
	if err != nil || len(files) != 2 {
		t.Fatalf("got %v %v", files, err)
	}
}

// Agents keep previews and whole worktrees of the project under .claude: copies of its code, not code of its own.
func TestSourceFilesLeavesOutTheCopiesUnderClaude(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".claude/worktrees/a/app/C.php", "x")
	write(t, root, "app/Claude/C.php", "x")
	files, real, err := PHPFiles(root)
	if err != nil || len(files) != 1 {
		t.Fatalf("got %v %v", files, err)
	}
	if rel, _ := filepath.Rel(real, files[0]); filepath.ToSlash(rel) != "app/Claude/C.php" {
		t.Fatalf("got %s", rel)
	}
	if files, _, err = PHPFiles(filepath.Join(root, ".claude/worktrees/a")); err != nil || len(files) != 1 {
		t.Fatalf("a root inside .claude must be read: %v %v", files, err)
	}
}
