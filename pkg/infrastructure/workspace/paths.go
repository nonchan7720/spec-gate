// Package workspace はリポジトリ（作業ツリー）のファイルシステムを見る。
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Paths は domain.PathChecker の実装。Root からの相対パスが実在するかを答える。
type Paths struct{ Root string }

// Exists は path がリポジトリ内に実在するファイルまたはディレクトリなら true。
// 絶対パスと、リポジトリの外を指すパス（../ で抜けるもの）は false。
func (p Paths) Exists(path string) bool {
	rel := filepath.FromSlash(strings.TrimSpace(path))
	if rel == "" || !filepath.IsLocal(rel) {
		return false
	}
	_, err := os.Stat(filepath.Join(p.Root, rel))
	return err == nil
}

// ReadFile は Root からの相対パスのファイルを読む（domain.FileReader の実装。オラクルの凍結ファイル用）。
// 絶対パスと、リポジトリの外を指すパスは読まない。
func (p Paths) ReadFile(path string) ([]byte, error) {
	rel := filepath.FromSlash(strings.TrimSpace(path))
	if rel == "" || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("リポジトリ内の相対パスではない: %q", path)
	}
	return os.ReadFile(filepath.Join(p.Root, rel))
}
