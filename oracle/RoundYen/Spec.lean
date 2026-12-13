/-!
金額の端数処理の主張（docs/spec/rounding.md）。このファイルは承認時に凍結する。

金額は JSON の数値を 10 進のまま表した `m × 10^(-e)`（m は仮数、e は 10 の指数）で受け取る。
浮動小数点は使わない。
-/

namespace RoundYen

/-- `f m e` が金額 `m × 10^(-e)` を円単位に丸めた結果であるための条件。

1. 「計算結果がマイナスになった場合は 0 とする」（マイナス金額）
2. 「円未満の端数は切り捨てる」（端数処理）: 結果 r は `r ≤ 金額 < r + 1` を満たす整数 -/
def Spec (f : Int → Nat → Int) : Prop :=
  ∀ (m : Int) (e : Nat),
    (m < 0 → f m e = 0) ∧
    (0 ≤ m → f m e * 10 ^ e ≤ m ∧ m < (f m e + 1) * 10 ^ e)

end RoundYen
