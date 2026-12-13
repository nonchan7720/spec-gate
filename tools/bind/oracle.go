package main

import "encoding/json"

// docs/spec/oracle.md の binding。抽出・承認の前に名前だけ登録する stub（null を返す）。
func oracleDiff(json.RawMessage) (any, error)        { return nil, nil }
func oracleProofStatus(json.RawMessage) (any, error) { return nil, nil }
func oracleHash(json.RawMessage) (any, error)        { return nil, nil }

func init() {
	register("oracle-diff", oracleDiff)
	register("oracle-proof-status", oracleProofStatus)
	register("oracle-hash", oracleHash)
}
