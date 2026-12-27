package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nonchan7720/spec-gate/pkg/domain"
)

type mapFiles map[string]string

func (m mapFiles) ReadFile(p string) ([]byte, error) {
	s, ok := m[p]
	if !ok {
		return nil, errors.New("no such file")
	}
	return []byte(s), nil
}

func withOracle(c domain.Claim) domain.Claim {
	lo, hi := 0.0, 10.0
	c.Fuzz = &domain.Fuzz{Runs: 1, Input: domain.FuzzInput{Type: "number", Min: &lo, Max: &hi}}
	c.Oracle = &domain.Oracle{Binding: "oracle", Proof: "proof", Frozen: []string{"b.lean", "a.lean"}}
	return c
}

// 仕様の表（docs/spec/oracle.md「オラクルの凍結」）の {"a.lean": "x", "b.lean": "y"} のハッシュ。
const abHash = "sha256:8085d1127f762a6c208c463e37fc710094af66b400f99ad7f4bbf3a5e3244024"

func TestApproveOracleHash(t *testing.T) {
	snaps := map[string]domain.Snapshot{"s.md#a": {Hash: "h1"}}

	t.Run("frozen のハッシュを approved.oracle_hash に書く", func(t *testing.T) {
		s, repo := newApprove([]domain.Claim{withOracle(mdClaim("A", "s.md#a", domain.KindExample, nil))}, snaps)
		s.Files = mapFiles{"a.lean": "x", "b.lean": "y"}
		if _, err := s.Approve(context.Background(), "A", "alice"); err != nil {
			t.Fatal(err)
		}
		if len(repo.saved) != 1 || repo.saved[0].Approved.OracleHash != abHash {
			t.Fatalf("oracle_hash = %+v", repo.saved)
		}
	})

	t.Run("読めない frozen があれば承認しない", func(t *testing.T) {
		s, repo := newApprove([]domain.Claim{withOracle(mdClaim("A", "s.md#a", domain.KindExample, nil))}, snaps)
		s.Files = mapFiles{"a.lean": "x"}
		_, err := s.Approve(context.Background(), "A", "alice")
		if err == nil || !strings.Contains(err.Error(), "b.lean") || len(repo.saved) != 0 {
			t.Fatalf("err = %v saved = %+v", err, repo.saved)
		}
	})

	t.Run("oracle の無い claim は oracle_hash を書かない", func(t *testing.T) {
		s, repo := newApprove([]domain.Claim{mdClaim("A", "s.md#a", domain.KindExample, nil)}, snaps)
		s.Files = mapFiles{}
		if _, err := s.Approve(context.Background(), "A", "alice"); err != nil {
			t.Fatal(err)
		}
		if repo.saved[0].Approved.OracleHash != "" {
			t.Fatalf("oracle_hash = %q", repo.saved[0].Approved.OracleHash)
		}
	})
}

func TestCheckOracleStale(t *testing.T) {
	snaps := map[string]domain.Snapshot{"s.md#a": {Hash: "h1"}, "s.md#b": {Hash: "h2-changed"}}
	approvedWith := func(h string) *domain.Approval {
		a := approved("h1")
		a.OracleHash = h
		return a
	}
	stalespec := withOracle(mdClaim("SPEC", "s.md#b", domain.KindExample, approvedWith("sha256:old")))
	stalespec.Approved.SourceHash = "h2"
	claims := []domain.Claim{
		withOracle(mdClaim("SAME", "s.md#a", domain.KindExample, approvedWith(abHash))),
		withOracle(mdClaim("CHANGED", "s.md#a", domain.KindExample, approvedWith("sha256:old"))),
		withOracle(mdClaim("NOHASH", "s.md#a", domain.KindExample, approvedWith(""))),
		stalespec,
	}
	s, _ := newCheck(claims, snaps, map[string]domain.Status{"SAME": domain.StatusPass, "CHANGED": domain.StatusPass, "NOHASH": domain.StatusPass, "SPEC": domain.StatusPass})
	s.Files = mapFiles{"a.lean": "x", "b.lean": "y"}
	rep, err := s.Run(context.Background(), CheckRequest{NoPlans: true})
	if err != nil {
		t.Fatal(err)
	}
	if r := statusOf(t, rep, "SAME"); r.Status != domain.StatusPass {
		t.Errorf("凍結ファイルが変わっていなければ checker へ進む: %s %s", r.Status, r.Detail)
	}
	for _, id := range []string{"CHANGED", "NOHASH"} {
		if r := statusOf(t, rep, id); r.Status != domain.StatusStale || !strings.Contains(r.Detail, "オラクルの凍結ファイルが承認後に変わった") {
			t.Errorf("%s: 凍結ファイルのハッシュが違えば stale: %s %s", id, r.Status, r.Detail)
		}
	}
	if r := statusOf(t, rep, "SPEC"); r.Status != domain.StatusStale || strings.Contains(r.Detail, "オラクル") {
		t.Errorf("仕様の変更で止まった claim はハッシュの比較まで進まない: %s %s", r.Status, r.Detail)
	}

	s.Files = mapFiles{"a.lean": "x"}
	rep, _ = s.Run(context.Background(), CheckRequest{NoPlans: true, Only: []string{"SAME"}})
	if r := statusOf(t, rep, "SAME"); r.Status != domain.StatusFail || !strings.Contains(r.Detail, "b.lean") {
		t.Errorf("読めない凍結ファイルがあれば fail: %s %s", r.Status, r.Detail)
	}
}
