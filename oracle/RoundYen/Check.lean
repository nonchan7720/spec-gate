import Lean.Elab.Command
import RoundYen.Impl

/-!
公理と版の検査（docs/spec/oracle.md「Lean のオラクル」）。この検査は承認時に凍結する。

`lake build` は `sorry` を警告で通すので、ここで定理が依存する公理を数え、
標準の 3 つ以外（`sorryAx`・`native_decide` の `Lean.ofReduceBool` など）があればビルドを失敗させる。
-/

open Lean Elab Command

/-- `Impl.lean` の定理が、`Spec.lean` の主張そのものを証明していること。 -/
example : RoundYen.Spec RoundYen.roundYen := RoundYen.roundYen_spec

run_cmd do
  unless Lean.versionString == "4.36.0" do
    throwError "Lean の版が固定した版（4.36.0）と違う: {Lean.versionString}"
  let axs ← liftCoreM <| Lean.collectAxioms ``RoundYen.roundYen_spec
  let allowed := [``propext, ``Classical.choice, ``Quot.sound]
  for a in axs do
    unless allowed.contains a do
      throwError "許可されていない公理に依存している: {a}"
