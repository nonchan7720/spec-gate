package main

import (
	"bytes"
	"strings"
	"testing"
)

func runBind(t *testing.T, name, in string) string {
	t.Helper()
	var out bytes.Buffer
	if err := funcs.run(name, strings.NewReader(`{"in": `+in+`}`), &out); err != nil {
		t.Fatalf("%s %s: %v", name, in, err)
	}
	return strings.TrimSpace(out.String())
}

// 仕様（docs/spec/oracle.md「オラクルとの照合」）の入出力表。
func TestOracleDiff(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"inputs": [1.5, 2.5], "actual": [1, 2], "expected": [1, 2]}`, `{"out":null}`},
		{`{"inputs": [1.5, 2.5], "actual": [2, 2], "expected": [1, 2]}`, `{"out":{"x":1.5,"actual":2,"expected":1}}`},
		{`{"inputs": [1.5, 2.5], "actual": [1, 3], "expected": [1, 2]}`, `{"out":{"x":2.5,"actual":3,"expected":2}}`},
		{`{"inputs": [0.5], "actual": [0], "expected": [0.0]}`, `{"out":null}`},
		{`{"inputs": [], "actual": [], "expected": []}`, `{"out":null}`},
	}
	for _, tc := range cases {
		if got := runBind(t, "oracle-diff", tc.in); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.in, got, tc.want)
		}
	}
	var out bytes.Buffer
	if err := funcs.run("oracle-diff", strings.NewReader(`{"in": {"inputs": [1], "actual": [1, 2], "expected": [1]}}`), &out); err == nil {
		t.Errorf("配列の長さが違えばエラー: %s", out.String())
	}
}

// 仕様（docs/spec/oracle.md「証明の検査」）の入出力表。
func TestOracleProofStatus(t *testing.T) {
	cases := []struct{ in, want string }{
		{`0`, `{"out":"proved"}`},
		{`1`, `{"out":"fail"}`},
		{`2`, `{"out":"fail"}`},
		{`127`, `{"out":"unverified"}`},
	}
	for _, tc := range cases {
		if got := runBind(t, "oracle-proof-status", tc.in); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.in, got, tc.want)
		}
	}
}

// 仕様（docs/spec/oracle.md「オラクルの凍結」）の入出力表。
func TestOracleHash(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"files": {"a.lean": "x"}}`, `{"out":"sha256:6f22d461bb8102b2b0751d7359ea72b1381cb7e6d34b895a1fa74a54d4bf64ab"}`},
		{`{"files": {"a.lean": "x", "b.lean": "y"}}`, `{"out":"sha256:8085d1127f762a6c208c463e37fc710094af66b400f99ad7f4bbf3a5e3244024"}`},
		{`{"files": {"b.lean": "y", "a.lean": "x"}}`, `{"out":"sha256:8085d1127f762a6c208c463e37fc710094af66b400f99ad7f4bbf3a5e3244024"}`},
		{`{"files": {"a.lean": "x", "b.lean": "z"}}`, `{"out":"sha256:e49e7e57e9ad63914c359fb416ca31bd46a8500bc6bda86df140d27bce84e786"}`},
	}
	for _, tc := range cases {
		if got := runBind(t, "oracle-hash", tc.in); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.in, got, tc.want)
		}
	}
}
