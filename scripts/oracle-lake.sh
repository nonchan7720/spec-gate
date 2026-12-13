#!/bin/sh
# 証明済みオラクルの Lake を呼ぶ（docs/spec/oracle.md「Lean のオラクル」）。このファイルは承認時に凍結する。
# Lean は任意の導入: mise で固定した版が入っていればそれを、無ければ PATH の lake を使う。
# どちらも無ければ 127 で終わる（spec-gate はオラクルを持つ claim を unverified にする）。
set -eu
version=4.36.0
if dir=$(mise where "lean@$version" 2>/dev/null) && [ -x "$dir/bin/lake" ]; then
  exec "$dir/bin/lake" "$@"
fi
if command -v lake >/dev/null 2>&1; then
  exec lake "$@"
fi
echo "lake が無い（mise run oracle:setup で Lean $version が入る）" >&2
exit 127
