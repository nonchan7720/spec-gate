# 証明済みオラクルによる検証 仕様

本書は kind: example の claim に、性質が証明された参照実装（オラクル）との照合を加える機能の仕様を定める。
各節の「binding」は、その節の入出力例を検証するコマンドである（stdin に `{"in": ...}`、stdout に `{"out": ...}`）。

## 背景

examples・holdout・fuzz は、有限個の入力で実装を確かめる。fuzz の properties は「出力が満たすべき性質」しか言えず、
出力の値そのものは確かめられない（`output <= max(input, 0)` は、切り捨てた値でなくても満たせる）。

オラクルは、仕様を定理証明支援系（このリポジトリでは Lean 4）で書いた参照実装である。仕様の主張を定理として書き、
その証明を機械（Lean のカーネル）が検査する。証明は誰が書いてもよい: AI が書いた証明でも、検査に通れば正しい。
spec-gate はオラクルが証明済みであることを確かめたうえで、fuzz の入力ごとに実装の出力をオラクルの出力と突き合わせる。

オラクルを書く言語は spec-gate は問わない。spec-gate が知るのは、オラクルを呼ぶコマンド、証明を検査するコマンド、
承認時に固定するファイルの 3 つだけである。

## オラクルとの照合

- kind: example の claim に `oracle:` を書ける。`oracle.binding` はオラクルを呼ぶコマンドで、claim の `binding` と同じ契約（stdin に `{"in": ...}`、stdout に `{"out": ...}`）に従う
- `oracle:` を書いた claim には `fuzz:` が必要。fuzz は、properties・relations・oracle のどれか 1 つ以上があれば書ける
- `check` は examples の各入力をオラクルにも流す。オラクルの出力が example の `out` と違えば fail にし、「オラクルが examples と食い違う」と、その入力・example の out・オラクルの出力を出す（オラクルの書き方が仕様の例と合っていない）
- examples がすべて通ったあと、fuzz の各入力 x について binding の出力とオラクルの出力を比べる。最初に違った x で fail にし、x・binding の出力・オラクルの出力・seed を出す
- 出力の比較は examples の期待値との比較と同じ（数値は型をそろえて比べる）
- オラクルが失敗した（終了コードが 0 でない・出力が JSON でない）ときは fail にし、オラクルの出力の末尾を出す
- 出力の末尾は、binding が失敗したときと同じく、stdout と stderr を合わせた出力の最後の 12 行とする
- holdout はオラクルと照合しない（holdout の期待値は人間が決める）

binding: `go run ./tools/bind oracle-diff`（入力は `{"inputs": 入力の配列, "actual": binding の出力の配列, "expected": オラクルの出力の配列}`、出力は最初に違った入力 `{"x": 入力, "actual": binding の出力, "expected": オラクルの出力}`。違いが無ければ null）

| 入力 | 出力 |
|---|---|
| `{"inputs": [1.5, 2.5], "actual": [1, 2], "expected": [1, 2]}` | `null` |
| `{"inputs": [1.5, 2.5], "actual": [2, 2], "expected": [1, 2]}` | `{"x": 1.5, "actual": 2, "expected": 1}` |
| `{"inputs": [1.5, 2.5], "actual": [1, 3], "expected": [1, 2]}` | `{"x": 2.5, "actual": 3, "expected": 2}` |
| `{"inputs": [0.5], "actual": [0], "expected": [0.0]}` | `null` |
| `{"inputs": [], "actual": [], "expected": []}` | `null` |

## 証明の検査

- `oracle.proof` は、オラクルの性質が証明されていることを確かめるコマンドである。終了コード 0 で証明済みとみなす
- `check` は、オラクルとの照合の前に `oracle.proof` を 1 回実行する。終了コードが 0 でも 127 でもなければ fail にし、「証明が通らない」と出力の末尾を出す。このときオラクルとの照合はしない
- 終了コードが 127（コマンドが見つからない。定理証明支援系が入っていない）なら、オラクルとの照合をせず、examples・properties・fuzz（properties と relations）だけで判定する。それらがすべて通っても pass にはせず unverified にし、「証明を検査できない」と出す。それらのどれかが落ちたら fail にする（fail を unverified より優先する）
- proof が失敗したときに出す出力の末尾は、binding が失敗したときと同じく、stdout と stderr を合わせた出力の最後の 12 行とする
- `oracle.binding` が `oracle.proof` の作った実行ファイルを呼べるよう、proof は照合の前に実行する
- 試し実行（承認前の dry-run）は proof を実行せず、オラクルとも照合しない（examples だけを binding に流す）

binding: `go run ./tools/bind oracle-proof-status`（入力は proof の終了コード、出力は判定）

| 入力 | 出力 |
|---|---|
| `0` | `"proved"` |
| `1` | `"fail"` |
| `2` | `"fail"` |
| `127` | `"unverified"` |

## オラクルの凍結

- `oracle.frozen` は、承認の時点で内容を固定するファイルの一覧である。定理の主張・入出力の変換・公理の検査・ビルド設定のように、変えると検証の意味が変わるファイルを書く。証明とオラクルの実装は書かない（エージェントが直してよい。主張が固定されていれば、証明が通る実装は仕様どおりである）
- `oracle:` を書くなら `oracle.binding`・`oracle.proof`・1 件以上の `oracle.frozen` が必要。どれかが欠けた claim は読み込みで拒否する
- `approve`（承認画面・リモート承認・まとめ承認を含む）は、frozen のファイルを読み、下のハッシュを `approved.oracle_hash` に書く。読めないファイルがあれば承認しない
- `check` は、承認の確認と仕様の変更の確認の次に、frozen のファイルのハッシュを `approved.oracle_hash` と比べる（それより前の段で unapproved・stale・fail になった claim は比べない。最初に引っかかった段で止める）。違えば stale にし、「オラクルの凍結ファイルが承認後に変わった」と出す。読めないファイルがあれば fail にする
- ハッシュは、frozen のパスをバイト順に並べ、各ファイルについて `<パス>` + NUL + `<内容の SHA-256 の 16 進>` + 改行 を連ねた文字列の SHA-256 を `sha256:<16 進>` で書いたものとする
- 変更検知（`check --changed`）では、frozen のファイルと、`oracle.binding`・`oracle.proof` の語のうちリポジトリ内に実在するパスも、claim が触るパスに加える。語の区切り方は `binding` と同じ（空白で区切り、前後のクォートを外し、`-` で始まる語と `://` を含む語は除く）

binding: `go run ./tools/bind oracle-hash`（入力は `{"files": {パス: 内容}}`、出力はハッシュ）

| 入力 | 出力 |
|---|---|
| `{"files": {"a.lean": "x"}}` | `"sha256:6f22d461bb8102b2b0751d7359ea72b1381cb7e6d34b895a1fa74a54d4bf64ab"` |
| `{"files": {"a.lean": "x", "b.lean": "y"}}` | `"sha256:8085d1127f762a6c208c463e37fc710094af66b400f99ad7f4bbf3a5e3244024"` |
| `{"files": {"b.lean": "y", "a.lean": "x"}}` | `"sha256:8085d1127f762a6c208c463e37fc710094af66b400f99ad7f4bbf3a5e3244024"` |
| `{"files": {"a.lean": "x", "b.lean": "z"}}` | `"sha256:e49e7e57e9ad63914c359fb416ca31bd46a8500bc6bda86df140d27bce84e786"` |

## Lean のオラクル

このリポジトリのオラクルは Lean 4 で書き、`oracle/` の Lake プロジェクトに置く。

- Lean は任意の導入とし、`mise.toml` の `[tools]` には入れない（展開後に約 3.1 GB あり、すべての環境に入れるには重い）。`mise run oracle:setup` で固定した版（4.36.0）を入れる。入っていない環境では、オラクルを持つ claim は unverified になる
- Lake は `scripts/oracle-lake.sh` から呼ぶ。mise で固定した版が入っていればそれを、無ければ PATH の `lake` を使い、どちらも無ければ終了コード 127 で終わる。`Check.lean` は Lean の版が固定した版と違えばエラーにする

- 定理の主張（仕様）は `Spec.lean`、実装と証明は `Impl.lean`、JSON の入出力は `Main.lean`、公理の検査は `Check.lean` に分ける。frozen には `Spec.lean`・`Main.lean`・`Check.lean`・`oracle/lakefile.toml`・`scripts/oracle-lake.sh` を書く
- `Check.lean` は、`Impl.lean` の定理が `Spec.lean` の主張そのものを証明していることを型で確かめ、その定理が依存する公理が `propext`・`Classical.choice`・`Quot.sound` だけであることを確かめる。`sorry`（`sorryAx`）や `native_decide`（`Lean.ofReduceBool`）に依存していればエラーにする。`lake build` は `sorry` を警告で通すため、この検査が要る
- `oracle.proof` は `scripts/oracle-lake.sh --dir oracle build` とし、`Check.lean` も既定のビルド対象に入れる
- 金額などの数値は浮動小数点（`Float`）ではなく、JSON の数値を 10 進のまま表した整数（仮数と 10 の指数）で扱う

## 変更履歴

- 2026-12-13 初版（ROUND-001 の端数処理を題材にした PoC）
- 2026-12-13 抽出で【要確認】になった箇所（出力の末尾、proof が 127 のときの fail の優先、パスを拾う語の区切り方、凍結ハッシュを比べる段）を確定
