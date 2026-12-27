import Lean.Data.Json
import RoundYen.Impl

open Lean

def run (line : String) : Except String Json := do
  let j ← Json.parse line
  match ← j.getObjVal? "in" with
  | .num n => pure (Json.mkObj [("out", Json.num (JsonNumber.fromInt (RoundYen.roundYen n.mantissa n.exponent)))])
  | v => throw s!"in が数値ではない: {v.compress}"

def main : IO UInt32 := do
  let line ← (← IO.getStdin).readToEnd
  match run line with
  | .ok j => IO.println j.compress; pure 0
  | .error e => IO.eprintln e; pure 1
