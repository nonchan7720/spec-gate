package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Oracle は性質が証明された参照実装（docs/spec/oracle.md）。
// spec-gate は証明の中身を知らず、呼ぶコマンド・証明を検査するコマンド・承認時に固定するファイルだけを持つ。
type Oracle struct {
	// Binding はオラクルを呼ぶコマンド。claim の binding と同じ契約（stdin {"in": ...} → stdout {"out": ...}）。
	Binding string `yaml:"binding"`
	// Proof は証明を検査するコマンド。終了コード 0 で証明済み、127 は検査できない（ProofStatusOf）。
	Proof string `yaml:"proof"`
	// Frozen は承認時に内容を固定するファイル（定理の主張・入出力の変換・公理の検査・ビルド設定）。
	Frozen []string `yaml:"frozen"`
}

func (o Oracle) validate() error {
	switch {
	case strings.TrimSpace(o.Binding) == "":
		return fmt.Errorf("oracle.binding が必要")
	case strings.TrimSpace(o.Proof) == "":
		return fmt.Errorf("oracle.proof が必要")
	case len(o.Frozen) == 0:
		return fmt.Errorf("oracle.frozen が 1 件以上必要（凍結の無いオラクルは中身を変えられる）")
	}
	for _, f := range o.Frozen {
		if strings.TrimSpace(f) == "" {
			return fmt.Errorf("oracle.frozen に空のパスがある")
		}
	}
	return nil
}

// touches はオラクルが触るパス: frozen と、binding・proof の語のうち実在するもの。
func (o Oracle) touches(exists func(string) bool) []string {
	var p []string
	for _, f := range o.Frozen {
		if rel, ok := cleanPath(f); ok {
			p = append(p, rel)
		}
	}
	p = append(p, commandPaths(o.Binding, exists)...)
	return append(p, commandPaths(o.Proof, exists)...)
}

// ProofStatus は oracle.proof の終了コードから決まる証明の状態。
type ProofStatus string

const (
	ProofProved     ProofStatus = "proved"
	ProofFail       ProofStatus = "fail"
	ProofUnverified ProofStatus = "unverified"
)

// ExitCommandNotFound は sh がコマンドを見つけられなかったときの終了コード。
const ExitCommandNotFound = 127

// ProofStatusOf: 0 は証明済み、127（定理証明支援系が入っていない）は検査できない、それ以外は証明が通らない。
func ProofStatusOf(exitCode int) ProofStatus {
	switch exitCode {
	case 0:
		return ProofProved
	case ExitCommandNotFound:
		return ProofUnverified
	default:
		return ProofFail
	}
}

// OracleMismatch は binding とオラクルの出力が違った入力。
type OracleMismatch struct {
	X        any `json:"x"`
	Actual   any `json:"actual"`
	Expected any `json:"expected"`
}

// FirstOracleMismatch は inputs[i] ごとに actual[i]（binding）と expected[i]（オラクル）を比べ、
// 最初に違った入力を返す。違いが無ければ nil。比較は examples の期待値と同じ Equal。
func FirstOracleMismatch(inputs, actual, expected []any) (*OracleMismatch, error) {
	if len(actual) != len(inputs) || len(expected) != len(inputs) {
		return nil, fmt.Errorf("inputs・actual・expected の長さが違う: %d / %d / %d", len(inputs), len(actual), len(expected))
	}
	for i, x := range inputs {
		if !Equal(expected[i], actual[i]) {
			return &OracleMismatch{X: x, Actual: actual[i], Expected: expected[i]}, nil
		}
	}
	return nil, nil
}

// FileReader はリポジトリ内のファイルを読む（オラクルの凍結ファイル用）。
type FileReader interface {
	ReadFile(path string) ([]byte, error)
}

// FrozenHash は frozen のファイルを読んで OracleHash を返す。読めないファイルがあればそのパスを示してエラー。
func FrozenHash(r FileReader, frozen []string) (string, error) {
	files := make(map[string][]byte, len(frozen))
	for _, f := range frozen {
		p, ok := cleanPath(f)
		if !ok {
			return "", fmt.Errorf("oracle.frozen のパスが不正: %q", f)
		}
		b, err := r.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("凍結ファイル %s を読めない: %w", p, err)
		}
		files[p] = b
	}
	return OracleHash(files), nil
}

// OracleHash は、パスをバイト順に並べ、`<パス> NUL <内容の SHA-256 の 16 進> 改行` を連ねた文字列の SHA-256。
func OracleHash(files map[string][]byte) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths) // Go の文字列比較はバイト順
	var b strings.Builder
	for _, p := range paths {
		sum := sha256.Sum256(files[p])
		b.WriteString(p)
		b.WriteByte(0)
		b.WriteString(hex.EncodeToString(sum[:]))
		b.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}
