package main

import (
	"encoding/json"

	"github.com/nonchan7720/spec-gate/pkg/domain"
)

// oracleDiff は docs/spec/oracle.md「オラクルとの照合」の binding。
// 入力 {"inputs", "actual", "expected"} の最初に違った入力を返す（違いが無ければ null）。
func oracleDiff(in json.RawMessage) (any, error) {
	var req struct {
		Inputs   []any `json:"inputs"`
		Actual   []any `json:"actual"`
		Expected []any `json:"expected"`
	}
	if err := json.Unmarshal(in, &req); err != nil {
		return nil, err
	}
	m, err := domain.FirstOracleMismatch(req.Inputs, req.Actual, req.Expected)
	if err != nil || m == nil {
		return nil, err
	}
	return m, nil
}

// oracleProofStatus は docs/spec/oracle.md「証明の検査」の binding。入力は proof の終了コード。
func oracleProofStatus(in json.RawMessage) (any, error) {
	var code int
	if err := json.Unmarshal(in, &code); err != nil {
		return nil, err
	}
	return domain.ProofStatusOf(code), nil
}

// oracleHash は docs/spec/oracle.md「オラクルの凍結」の binding。入力は {"files": {パス: 内容}}。
func oracleHash(in json.RawMessage) (any, error) {
	var req struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(in, &req); err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(req.Files))
	for p, s := range req.Files {
		files[p] = []byte(s)
	}
	return domain.OracleHash(files), nil
}

func init() {
	register("oracle-diff", oracleDiff)
	register("oracle-proof-status", oracleProofStatus)
	register("oracle-hash", oracleHash)
}
