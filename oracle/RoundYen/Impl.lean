import RoundYen.Spec

namespace RoundYen

/-- 円未満を切り捨て、負は 0 にする。m × 10^(-e) が金額。 -/
def roundYen (m : Int) (e : Nat) : Int :=
  if m < 0 then 0 else m / 10 ^ e

theorem roundYen_spec : Spec roundYen := by
  intro m e
  have hp : (0 : Int) < 10 ^ e := Int.pow_pos (by decide)
  refine ⟨fun h => by simp [roundYen, h], fun h => ?_⟩
  have hn : ¬ m < 0 := by omega
  simp only [roundYen, hn, ite_false]
  have h1 := Int.emod_add_mul_ediv m (10 ^ e)
  have h2 := Int.emod_nonneg m (Int.ne_of_gt hp)
  have h3 := Int.emod_lt_of_pos m hp
  constructor
  · rw [Int.mul_comm]; omega
  · rw [Int.add_mul, Int.one_mul, Int.mul_comm]; omega

end RoundYen
