package checker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/nonchan7720/spec-gate/pkg/domain"
	"github.com/nonchan7720/spec-gate/pkg/internal/textutil"
)

// ExampleChecker は binding コマンドに {"in": ...} を渡し、{"out": ...} を期待値と比較する。
// 言語非依存。TypeScript なら tools/call.ts、Go なら go run ./tools/call など、
// 「stdin JSON → stdout JSON」の契約を満たすコマンドなら何でもよい。
type ExampleChecker struct{ runner bindingRunner }

// bindingRunner は stdin つきでコマンドを実行する（テストでは偽物に差し替える）。
type bindingRunner interface {
	run(ctx context.Context, command string, stdin []byte) (string, error)
}

func NewExample(r ShellRunner) *ExampleChecker { return &ExampleChecker{runner: r} }

func (ExampleChecker) Kind() domain.ClaimKind { return domain.KindExample }

func (e *ExampleChecker) Check(ctx context.Context, c domain.Claim, opt domain.CheckOptions) domain.Result {
	res := domain.Result{ID: c.ID, Title: c.Title, Status: domain.StatusPass}
	var failures []string

	// proof は照合の前に 1 回だけ（オラクルの binding が proof の作った実行ファイルを呼べるように）
	var oracle func(x any) (any, error)
	proofMissing := "" // proof が 127 のときの出力（検査できなかった理由）
	if c.Oracle != nil {
		switch out, err := e.runner.run(ctx, c.Oracle.Proof, nil); domain.ProofStatusOf(exitCode(err)) {
		case domain.ProofProved:
			oracle = e.caller(ctx, c.Oracle.Binding, "オラクル")
		case domain.ProofUnverified:
			proofMissing = textutil.Tail(out, 12)
			if proofMissing == "" {
				proofMissing = "（出力なし）"
			}
		default:
			failures = append(failures, fmt.Sprintf("証明が通らない (%v)。オラクルとは照合しない\n    $ %s\n    %s",
				err, c.Oracle.Proof, indent(textutil.Tail(out, 12))))
		}
	}

	for i, ex := range c.Examples {
		in, _ := json.Marshal(map[string]any{"in": ex.In})
		out, err := e.runner.run(ctx, c.Binding, in)
		if err != nil {
			// binding 自体が壊れているなら全 example で同じ失敗になるので 1 回で打ち切る
			failures = append(failures, fmt.Sprintf("examples[%d]: binding が失敗 (%v)。残り %d 件はスキップ\n    $ %s\n    %s",
				i, err, len(c.Examples)-i-1, c.Binding, indent(textutil.Tail(out, 12))))
			break
		}
		var got struct {
			Out any `json:"out"`
		}
		if err := json.Unmarshal([]byte(lastJSONLine(out)), &got); err != nil {
			failures = append(failures, fmt.Sprintf("examples[%d]: 出力が JSON ではない: %s", i, truncate(out, 200)))
			continue
		}
		if !domain.Equal(ex.Out, got.Out) {
			note := ""
			if ex.Note != "" {
				note = " (" + ex.Note + ")"
			}
			failures = append(failures, fmt.Sprintf("examples[%d]%s: in=%v 期待=%v 実際=%v", i, note, ex.In, ex.Out, got.Out))
			continue
		}
		for _, p := range c.Properties {
			ok, err := domain.EvalProperty(p, ex.In, got.Out)
			if err != nil {
				failures = append(failures, fmt.Sprintf("property %q: %v", p, err))
			} else if !ok {
				failures = append(failures, fmt.Sprintf("examples[%d]: 実際の出力 %v が property %q を満たさない", i, got.Out, p))
			}
		}
	}
	if oracle != nil {
		failures = append(failures, oracleAgainstExamples(c.Examples, oracle)...)
	}
	// examples が通ったときだけ fuzz を回す（不一致があれば既に fail で、binding の呼び出しを増やさない）
	if len(failures) == 0 && c.Fuzz != nil {
		if msg := e.fuzz(ctx, c, oracle); msg != "" {
			failures = append(failures, msg)
		}
	}
	if len(opt.Holdout) > 0 {
		results := e.checkHoldout(ctx, c, opt.Holdout)
		for _, r := range results {
			if !r.Pass {
				failures = append(failures, domain.HoldoutSummary(results))
				break
			}
		}
	}
	switch {
	case len(failures) > 0:
		res.Status = domain.StatusFail
		res.Detail = strings.Join(failures, "\n")
	case proofMissing != "":
		// fail は unverified より優先する（上の case）。ここに来るのは、オラクル以外がすべて通ったとき
		res.Status = domain.StatusUnverified
		res.Detail = fmt.Sprintf("証明を検査できない（exit %d: 定理証明支援系が見つからない）。オラクルとは照合していない\n    $ %s\n    %s",
			domain.ExitCommandNotFound, c.Oracle.Proof, indent(proofMissing))
	}
	return res
}

// oracleAgainstExamples はオラクルに examples の入力を流し、example の out と違うものを返す
// （オラクルの書き方が仕様の例と合っていない）。
func oracleAgainstExamples(examples []domain.Example, oracle func(x any) (any, error)) []string {
	var failures []string
	for i, ex := range examples {
		got, err := oracle(ex.In)
		if err != nil {
			return append(failures, fmt.Sprintf("examples[%d]: %v", i, err))
		}
		if !domain.Equal(ex.Out, got) {
			failures = append(failures, fmt.Sprintf("examples[%d]: オラクルが examples と食い違う: in=%v example の out=%v オラクルの出力=%v", i, ex.In, ex.Out, got))
		}
	}
	return failures
}

// exitCode はコマンドの終了コード。err が nil なら 0、終了コードを持たないエラー（起動できない等）は -1。
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ec interface{ ExitCode() int }
	if errors.As(err, &ec) {
		return ec.ExitCode()
	}
	return -1
}

// Probe は examples だけを binding に流す試し実行（fuzz・holdout・properties は見ない）。
// binding が失敗するか出力が JSON でなければ Error、期待と違う例は Mismatch に数える。
func (e *ExampleChecker) Probe(ctx context.Context, c domain.Claim) domain.DryRun {
	d := domain.DryRun{Total: len(c.Examples)}
	if !c.NeedsDryRun() {
		return domain.DryRun{}
	}
	for _, ex := range c.Examples {
		in, _ := json.Marshal(map[string]any{"in": ex.In})
		out, err := e.runner.run(ctx, c.Binding, in)
		if err != nil {
			d.Error = fmt.Sprintf("binding が失敗 (%v): %s", err, lastLine(out))
			return d
		}
		var got struct {
			Out any `json:"out"`
		}
		if err := json.Unmarshal([]byte(lastJSONLine(out)), &got); err != nil {
			d.Error = "出力が JSON ではない: " + firstLine(out)
			return d
		}
		if !domain.Equal(ex.Out, got.Out) {
			d.Mismatch++
		}
	}
	return d
}

// lastLine は失敗した binding の出力から理由になる最後の行を返す。`go run` が最後に付ける
// 「exit status N」は終了コードと同じで理由にならないので飛ばす。
func lastLine(s string) string {
	for _, line := range slices.Backward(strings.Split(strings.TrimSpace(s), "\n")) {
		l := strings.TrimSpace(line)
		if l != "" && !exitStatusLine.MatchString(l) {
			return l
		}
	}
	return ""
}

var exitStatusLine = regexp.MustCompile(`^exit status \d+$`)

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// caller は stdin JSON → stdout JSON の契約のコマンドを呼ぶ関数を返す。結果は入力ごとに 1 回だけ求めて使い回す。
// label は失敗したときの表示（binding / オラクル）。
func (e *ExampleChecker) caller(ctx context.Context, command, label string) func(x any) (any, error) {
	cache := map[string]any{}
	return func(x any) (any, error) {
		key, _ := json.Marshal(x)
		if out, ok := cache[string(key)]; ok {
			return out, nil
		}
		in, _ := json.Marshal(map[string]any{"in": x})
		out, err := e.runner.run(ctx, command, in)
		if err != nil {
			return nil, fmt.Errorf("%sが失敗 (%v)\n    $ %s\n    %s", label, err, command, indent(textutil.Tail(out, 12)))
		}
		var got struct {
			Out any `json:"out"`
		}
		if err := json.Unmarshal([]byte(lastJSONLine(out)), &got); err != nil {
			return nil, fmt.Errorf("%sの出力が JSON ではない: %s", label, truncate(out, 200))
		}
		cache[string(key)] = got.Out
		return got.Out, nil
	}
}

// fuzz は seed から生成した入力で、オラクルとの一致・properties・relations を評価し、最初の反例を返す（無ければ ""）。
// binding の結果は入力ごとに 1 回だけ求めて使い回すので、呼び出しは
// runs ×（1 + relations 中の f(...) の数）回を超えない。oracle が nil ならオラクルとは照合しない。
func (e *ExampleChecker) fuzz(ctx context.Context, c domain.Claim, oracle func(x any) (any, error)) string {
	seed := c.Fuzz.EffectiveSeed(c.ID)
	call := e.caller(ctx, c.Binding, "binding ")

	inputs := c.Fuzz.Inputs(c.ID)
	for i, x := range inputs {
		where := fmt.Sprintf("fuzz: 反例 x=%v（seed=%d, %d/%d 件目。claim に seed: %d を書けば再現する）", x, seed, i+1, len(inputs), seed)
		out, err := call(x)
		if err != nil {
			return fmt.Sprintf("%s: %v", where, err)
		}
		if oracle != nil {
			want, err := oracle(x)
			if err != nil {
				return fmt.Sprintf("%s: %v", where, err)
			}
			if m, _ := domain.FirstOracleMismatch([]any{x}, []any{out}, []any{want}); m != nil {
				return fmt.Sprintf("%s: binding の出力 %v がオラクルの出力 %v と違う", where, out, want)
			}
		}
		for _, p := range c.Properties {
			ok, err := domain.EvalProperty(p, x, out)
			if err != nil {
				return fmt.Sprintf("%s: property %q を評価できない: %v", where, p, err)
			}
			if !ok {
				return fmt.Sprintf("%s: 出力 %v が property %q を満たさない", where, out, p)
			}
		}
		for _, r := range c.Relations {
			ok, err := domain.EvalRelation(r, x, call)
			if err != nil {
				return fmt.Sprintf("%s: relation %q を評価できない: %v", where, r, err)
			}
			if !ok {
				return fmt.Sprintf("%s: relation %q を満たさない", where, r)
			}
		}
	}
	return ""
}

// checkHoldout は holdout を binding に流し、1 件ごとの一致だけを返す。
// 期待値は平文で持たないので、実際の出力の正規化 JSON の SHA-256 を out_sha256 と比べ、
// properties は holdout の in と実際の出力で評価する。
// 入力・期待値・実際の値・binding の出力（エラー出力に入力が混ざることがある）は返さない。
// binding が落ちたら残りは流さず不一致として数える（壊れた binding を何度も呼ばない）。
func (e *ExampleChecker) checkHoldout(ctx context.Context, c domain.Claim, holdout []domain.HoldoutExample) []domain.HoldoutResult {
	results := make([]domain.HoldoutResult, len(holdout))
	for i, ex := range holdout {
		in, _ := json.Marshal(map[string]any{"in": ex.In})
		out, err := e.runner.run(ctx, c.Binding, in)
		if err != nil {
			break // results[i:] は Pass: false のまま
		}
		var got struct {
			Out any `json:"out"`
		}
		if json.Unmarshal([]byte(lastJSONLine(out)), &got) != nil {
			continue
		}
		if h, err := domain.OutputHash(got.Out); err != nil || h != ex.OutSHA256 {
			continue
		}
		pass := true
		for _, p := range c.Properties {
			if ok, err := domain.EvalProperty(p, ex.In, got.Out); err != nil || !ok {
				pass = false
				break
			}
		}
		results[i].Pass = pass
	}
	return results
}

// 出力にログが混ざることがあるので、最後の JSON らしき行を取る。
func lastJSONLine(s string) string {
	lines := strings.Split(s, "\n")
	for _, line := range slices.Backward(lines) {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "{") {
			return l
		}
	}
	return s
}

func indent(s string) string { return strings.ReplaceAll(s, "\n", "\n    ") }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
