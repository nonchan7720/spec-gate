#!/bin/sh
# 証明済みオラクルの Lake を呼ぶ（docs/spec/oracle.md「Lean のオラクル」）。このファイルは承認時に凍結する。
# Lean は任意の導入: mise で固定した版（mise run oracle:setup）が入っていればそれを、無ければ PATH の lake を使う。
# mise の入れ先を直接見る（mise where はリポジトリの mise.toml が trust されていないと失敗し、入っているのに無いと判断してしまう）。
# どちらも無ければ 127 で終わる（spec-gate はオラクルを持つ claim を unverified にする）。
set -eu
version=4.36.0
lake="${MISE_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/mise}/installs/lean/$version/bin/lake"
if [ -x "$lake" ]; then
  exec "$lake" "$@"
fi
if command -v lake >/dev/null 2>&1; then
  exec lake "$@"
fi
echo "lake が無い（$lake も PATH にも無い。mise run oracle:setup で Lean $version が入る）" >&2
exit 127
