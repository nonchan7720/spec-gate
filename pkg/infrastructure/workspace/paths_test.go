package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathsExists(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src", "payroll"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "payroll", "round.ts"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// リポジトリの外にあるファイル（../outside.ts で指せる）
	outside := filepath.Join(filepath.Dir(root), "outside.ts")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	p := Paths{Root: root}
	cases := map[string]bool{
		"src/payroll/round.ts":   true,  // ファイル
		"src/payroll":            true,  // ディレクトリ
		"./src/payroll/round.ts": true,  // 先頭の ./ は無視
		"src/payroll/util.ts":    false, // 実在しない
		"roundYen":               false, // パスでない語
		"../outside.ts":          false, // リポジトリの外
		outside:                  false, // 絶対パス
		"":                       false,
	}
	for in, want := range cases {
		if got := p.Exists(in); got != want {
			t.Errorf("Exists(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestPathsReadFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "oracle"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "oracle", "Spec.lean"), []byte("theorem"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := Paths{Root: root}
	if b, err := p.ReadFile("oracle/Spec.lean"); err != nil || string(b) != "theorem" {
		t.Fatalf("リポジトリ内のファイルを読む: %q %v", b, err)
	}
	for _, bad := range []string{"../x", "/etc/hostname", "", "oracle/missing.lean"} {
		if _, err := p.ReadFile(bad); err == nil {
			t.Errorf("%q: リポジトリの外・空・無いファイルはエラー", bad)
		}
	}
}
