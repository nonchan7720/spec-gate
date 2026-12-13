package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nonchan7720/spec-gate/pkg/domain"
)

// exitErr は終了コードを持つエラー（*exec.ExitError の代わり）。
type exitErr int

func (e exitErr) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitErr) ExitCode() int { return int(e) }

// fakeOracleRunner は binding・オラクル・proof の 3 つのコマンドを Go の関数で置き換え、呼ばれた順を記録する。
type fakeOracleRunner struct {
	binding, oracle func(x float64) any
	proofCode       int
	proofOut        string
	oracleCode      int
	calls           []string
}

func (f *fakeOracleRunner) run(_ context.Context, command string, stdin []byte) (string, error) {
	f.calls = append(f.calls, command)
	if command == "proof" {
		if f.proofCode != 0 {
			return f.proofOut, exitErr(f.proofCode)
		}
		return "Build completed", nil
	}
	var req struct {
		In float64 `json:"in"`
	}
	if err := json.Unmarshal(stdin, &req); err != nil {
		return "", err
	}
	fn := f.binding
	if command == "oracle" {
		if f.oracleCode != 0 {
			return "oracle: 入力が読めない", exitErr(f.oracleCode)
		}
		fn = f.oracle
	}
	b, _ := json.Marshal(map[string]any{"out": fn(req.In)})
	return string(b), nil
}

func (f *fakeOracleRunner) count(command string) int {
	n := 0
	for _, c := range f.calls {
		if c == command {
			n++
		}
	}
	return n
}

func roundYen(x float64) any {
	if x < 0 {
		return 0
	}
	return math.Floor(x)
}

func oracleExampleClaim() domain.Claim {
	lo, hi := -1000.0, 1000.0
	return domain.Claim{
		ID: "OR-1", Kind: domain.KindExample, Title: "t",
		Source:   domain.Source{Type: domain.SourceMarkdown, Ref: "spec.md#x"},
		Binding:  "cmd",
		Examples: []domain.Example{{In: 1234.56, Out: 1234}, {In: 0.01, Out: 0}},
		Fuzz:     &domain.Fuzz{Runs: 30, Input: domain.FuzzInput{Type: "number", Min: &lo, Max: &hi}},
		Oracle:   &domain.Oracle{Binding: "oracle", Proof: "proof", Frozen: []string{"Spec.lean"}},
	}
}

func TestExampleOracle(t *testing.T) {
	check := func(r *fakeOracleRunner, c domain.Claim) domain.Result {
		return (&ExampleChecker{runner: r}).Check(context.Background(), c, domain.CheckOptions{})
	}

	t.Run("実装がオラクルと一致すれば pass。proof は照合の前に 1 回だけ", func(t *testing.T) {
		r := &fakeOracleRunner{binding: roundYen, oracle: roundYen}
		res := check(r, oracleExampleClaim())
		if res.Status != domain.StatusPass {
			t.Fatalf("pass のはず: %s %s", res.Status, res.Detail)
		}
		if r.calls[0] != "proof" || r.count("proof") != 1 {
			t.Fatalf("proof は最初に 1 回: %v", r.calls)
		}
		if got := r.count("oracle"); got != 2+30 {
			t.Fatalf("オラクルは examples 2 件 + fuzz 30 件: %d", got)
		}
	})

	t.Run("fuzz で実装とオラクルが違えば fail にし、x・両方の出力・seed を出す", func(t *testing.T) {
		// examples（1234.56 と 0.01）だけ合わせ、それ以外は四捨五入する実装
		r := &fakeOracleRunner{oracle: roundYen, binding: func(x float64) any {
			if x == 1234.56 || x == 0.01 {
				return roundYen(x)
			}
			return math.Max(0, math.Round(x))
		}}
		c := oracleExampleClaim()
		res := check(r, c)
		if res.Status != domain.StatusFail {
			t.Fatalf("fail のはず: %s", res.Status)
		}
		var x float64
		for _, in := range c.Fuzz.Inputs(c.ID) {
			if v := in.(float64); math.Max(0, math.Round(v)) != math.Max(0, math.Floor(v)) {
				x = v
				break
			}
		}
		for _, want := range []string{"反例", fmt.Sprintf("x=%v", x), fmt.Sprintf("seed=%d", c.Fuzz.EffectiveSeed(c.ID)), "オラクル"} {
			if !strings.Contains(res.Detail, want) {
				t.Errorf("detail に %q を含むべき: %s", want, res.Detail)
			}
		}
	})

	t.Run("オラクルが examples と食い違えば fail（オラクルの書き方が仕様の例と合っていない）", func(t *testing.T) {
		r := &fakeOracleRunner{binding: roundYen, oracle: func(x float64) any { return math.Round(x) }}
		res := check(r, oracleExampleClaim())
		if res.Status != domain.StatusFail || !strings.Contains(res.Detail, "オラクルが examples と食い違う") ||
			!strings.Contains(res.Detail, "1234.56") || !strings.Contains(res.Detail, "1235") {
			t.Fatalf("入力・example の out・オラクルの出力を出して fail: %s %s", res.Status, res.Detail)
		}
	})

	t.Run("オラクルが失敗したら fail にして出力の末尾を出す", func(t *testing.T) {
		r := &fakeOracleRunner{binding: roundYen, oracleCode: 1}
		res := check(r, oracleExampleClaim())
		if res.Status != domain.StatusFail || !strings.Contains(res.Detail, "オラクルが失敗") || !strings.Contains(res.Detail, "入力が読めない") {
			t.Fatalf("fail のはず: %s %s", res.Status, res.Detail)
		}
	})

	t.Run("proof が通らなければ fail にし、出力の最後の 12 行を出し、オラクルと照合しない", func(t *testing.T) {
		var lines []string
		for i := 1; i <= 20; i++ {
			lines = append(lines, fmt.Sprintf("line%02d", i))
		}
		r := &fakeOracleRunner{binding: roundYen, oracle: roundYen, proofCode: 1, proofOut: strings.Join(lines, "\n")}
		res := check(r, oracleExampleClaim())
		if res.Status != domain.StatusFail || !strings.Contains(res.Detail, "証明が通らない") {
			t.Fatalf("fail のはず: %s %s", res.Status, res.Detail)
		}
		if !strings.Contains(res.Detail, "line09") || strings.Contains(res.Detail, "line08") || !strings.Contains(res.Detail, "line20") {
			t.Fatalf("出力の最後の 12 行（line09〜line20）: %s", res.Detail)
		}
		if r.count("oracle") != 0 {
			t.Fatalf("オラクルと照合しない: %v", r.calls)
		}
	})

	t.Run("proof が 127 なら照合せず、ほかが通っても unverified", func(t *testing.T) {
		r := &fakeOracleRunner{binding: roundYen, oracle: roundYen, proofCode: 127, proofOut: "lake が無い"}
		res := check(r, oracleExampleClaim())
		if res.Status != domain.StatusUnverified || !strings.Contains(res.Detail, "証明を検査できない") || !strings.Contains(res.Detail, "lake が無い") {
			t.Fatalf("unverified のはず: %s %s", res.Status, res.Detail)
		}
		if r.count("oracle") != 0 {
			t.Fatalf("オラクルと照合しない: %v", r.calls)
		}
	})

	t.Run("proof が 127 でも examples が落ちれば fail（fail を優先）", func(t *testing.T) {
		r := &fakeOracleRunner{binding: func(x float64) any { return math.Round(x) }, oracle: roundYen, proofCode: 127}
		res := check(r, oracleExampleClaim())
		if res.Status != domain.StatusFail {
			t.Fatalf("fail のはず: %s %s", res.Status, res.Detail)
		}
	})

	t.Run("試し実行は proof もオラクルも呼ばない", func(t *testing.T) {
		r := &fakeOracleRunner{binding: roundYen, oracle: roundYen}
		d := (&ExampleChecker{runner: r}).Probe(context.Background(), oracleExampleClaim())
		if d.State() != domain.DryRunPass || r.count("proof") != 0 || r.count("oracle") != 0 {
			t.Fatalf("examples だけを binding に流す: %+v %v", d, r.calls)
		}
	})
}
