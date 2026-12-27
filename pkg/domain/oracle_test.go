package domain

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func oracleClaim() Claim {
	lo, hi := 0.0, 100.0
	return Claim{
		ID: "O-1", Kind: KindExample, Title: "t",
		Source:   Source{Type: SourceMarkdown, Ref: "s.md#x"},
		Binding:  "npx tsx tools/call.ts src/payroll/round.ts roundYen",
		Examples: []Example{{In: 1.5, Out: 1}},
		Fuzz:     &Fuzz{Runs: 10, Input: FuzzInput{Type: "number", Min: &lo, Max: &hi}},
		Oracle: &Oracle{
			Binding: "oracle/.lake/build/bin/roundyen",
			Proof:   "scripts/oracle-lake.sh --dir oracle build",
			Frozen:  []string{"oracle/RoundYen/Spec.lean"},
		},
	}
}

func TestOracleValidate(t *testing.T) {
	if err := oracleClaim().Validate(); err != nil {
		t.Fatalf("oracle と fuzz だけの claim は受理する（properties も relations も無くてよい）: %v", err)
	}
	cases := []struct {
		name string
		edit func(c *Claim)
		want string
	}{
		{"kind: example 以外", func(c *Claim) { c.Kind = KindManual; c.Fuzz = nil }, "oracle は kind: example だけ"},
		{"fuzz が無い", func(c *Claim) { c.Fuzz = nil }, "oracle には fuzz が必要"},
		{"oracle.binding が無い", func(c *Claim) { c.Oracle.Binding = "" }, "oracle.binding"},
		{"oracle.proof が無い", func(c *Claim) { c.Oracle.Proof = " " }, "oracle.proof"},
		{"oracle.frozen が無い", func(c *Claim) { c.Oracle.Frozen = nil }, "oracle.frozen"},
		{"oracle.frozen に空のパス", func(c *Claim) { c.Oracle.Frozen = []string{""} }, "oracle.frozen"},
		{"fuzz に評価するものが無い（oracle も無い）", func(c *Claim) { c.Oracle = nil }, "properties か relations か oracle"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := oracleClaim()
			tc.edit(&c)
			err := c.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestOracleMismatch(t *testing.T) {
	m, err := FirstOracleMismatch([]any{1.5, 2.5}, []any{1.0, 3.0}, []any{1, 2})
	if err != nil || m == nil || m.X != 2.5 || m.Actual != 3.0 || m.Expected != 2 {
		t.Fatalf("最初に違った入力を返す: %+v %v", m, err)
	}
	if m, err := FirstOracleMismatch([]any{0.5}, []any{0}, []any{0.0}); err != nil || m != nil {
		t.Fatalf("数値は型をそろえて比べる: %+v %v", m, err)
	}
	if _, err := FirstOracleMismatch([]any{1}, []any{1, 2}, []any{1}); err == nil {
		t.Fatal("長さが違えばエラー")
	}
}

func TestProofStatusOf(t *testing.T) {
	for code, want := range map[int]ProofStatus{0: ProofProved, 1: ProofFail, 2: ProofFail, -1: ProofFail, 127: ProofUnverified} {
		if got := ProofStatusOf(code); got != want {
			t.Errorf("ProofStatusOf(%d) = %s, want %s", code, got, want)
		}
	}
}

type mapFiles map[string]string

func (m mapFiles) ReadFile(p string) ([]byte, error) {
	s, ok := m[p]
	if !ok {
		return nil, errors.New("no such file: " + p)
	}
	return []byte(s), nil
}

func TestFrozenHash(t *testing.T) {
	files := mapFiles{"b.lean": "y", "a.lean": "x"}
	h, err := FrozenHash(files, []string{"b.lean", "a.lean"})
	if err != nil || h != "sha256:8085d1127f762a6c208c463e37fc710094af66b400f99ad7f4bbf3a5e3244024" {
		t.Fatalf("仕様の表と同じハッシュ（パスの順序に依らない）: %s %v", h, err)
	}
	if h2, _ := FrozenHash(files, []string{"./a.lean", "b.lean"}); h2 != h {
		t.Fatalf("./ は正規化する: %s", h2)
	}
	if _, err := FrozenHash(files, []string{"a.lean", "missing.lean"}); err == nil || !strings.Contains(err.Error(), "missing.lean") {
		t.Fatalf("読めないファイルはエラーでパスを示す: %v", err)
	}
}

func TestTouchesOracle(t *testing.T) {
	c := oracleClaim()
	exists := func(p string) bool {
		switch p {
		case "tools/call.ts", "src/payroll/round.ts", "scripts/oracle-lake.sh", "oracle":
			return true
		}
		return false // oracle/.lake/build/bin/roundyen はビルド前で実在しない
	}
	got := c.Touches(exists)
	sort.Strings(got)
	want := []string{"oracle", "oracle/RoundYen/Spec.lean", "scripts/oracle-lake.sh", "src/payroll/round.ts", "tools/call.ts"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("frozen と、oracle の binding・proof の語のうち実在するパスを加える: got %v want %v", got, want)
	}
}
