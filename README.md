# Agentic Harness

Codex と Claude Code に、コード変更・テスト・プルリクエスト（PR）の作成をまとめて依頼できるプラグインです。変えたい動作と合格条件、許可する操作を伝え、作業報告や PR で変更と検証結果を確認します。GitHub.com の自動マージは、対象を事前に許可し、独立した CI と専用のマージ権限を設定した場合に使えます。

## 導入して Skill を呼び出す

### Codex

```sh
codex plugin marketplace add zawakichi/agentic-harness
codex plugin add agentic-harness@agentic-harness
```

変更対象のリポジトリで Codex を開き、入力欄で `$` を入力して `autonomous-run` を選びます。clone 済みの Plugin を使う場合は、`marketplace add` にローカルのリポジトリパスを渡せます。

### Claude Code

Plugin を clone し、2 行目のパスを clone 先に置き換えて、変更対象のリポジトリで起動します。

```sh
git clone https://github.com/zawakichi/agentic-harness.git
claude --plugin-dir /path/to/agentic-harness
```

入力欄で `/agentic-harness:autonomous-run` を指定します。

任意の `SessionStart` Hook は、Skill の案内をセッション開始時に渡します。実行にはホストの対応と信頼設定、`python3` が必要です。[導入と Hook の詳細](https://zawakichi.github.io/agentic-harness/#install) · [autonomous-run Skill](skills/autonomous-run/SKILL.md)

## 依頼と結果の確認

対象リポジトリ、変えたい動作、合格条件、push や PR 作成など許可する操作を伝えます。既存の仕様や受入条件があればその場所も指定します。ホストとリポジトリの権限・承認手順が適用されます。[依頼と承認の詳細](https://zawakichi.github.io/agentic-harness/#contract)

> 期限切れ注文を再試行できるようにし、同じ注文を 2 回再試行しても二重処理されないことをテストしてください。作業ブランチへの push と main 宛ての PR 作成まで許可します。マージは私が行います。

作業報告や PR（GitLab では MR）で、変更内容、実行した検証と結果、残っている確認事項を見ます。PR を依頼した場合はリンクとマージ先も確認します。保留時は停止理由と、再開に必要な判断や権限を確認します。[完了・保留時の確認事項](https://zawakichi.github.io/agentic-harness/#results)

## GitHub.com の自動マージ

対象リポジトリ・マージ先・変更範囲を許可し、独立した受入チェックと発行元 GitHub App を必須とする Ruleset を設定します。検証とマージは信頼された実行環境から起動し、マージには Ruleset が適用される専用の権限を使います。設定と許可が済んだら、受入チェックに合格した PR の自動マージを依頼できます。[利用条件と PR の確認方法](https://zawakichi.github.io/agentic-harness/#github) · [設定手順と実行コマンド](skills/autonomous-run/references/delivery.md#automatic-handoff-on-githubcom)

## 検証

Python 3.10 以上、uv、Bun を用意します。最後のコマンドは Claude Code CLI で Plugin の定義を検証します。[CI の検証手順](.github/workflows/checks.yml)

```sh
uv run --no-config --no-project --offline --no-python-downloads --python python3 -- python -m unittest discover -s tests -v
uv run --no-config --no-project --offline --no-python-downloads --python python3 -- python -m unittest discover -s examples/document-delete -v
claude plugin validate .
```

公開テストは Plugin の定義、Hook の案内出力、PR の選定とマージ判定などを確認します。GitHub.com の検証用 PR では、チェック失敗時や古い候補でマージが止まり、合格した候補はマージされることと、作成済み PR の自動選定からマージまでを確認済みです。[検証状況とパイロットの記録](https://github.com/zawakichi/agentic-harness/blob/main/docs/delivery-loop.md#githubcom-%E3%81%A7%E3%81%AE%E5%AE%9F%E8%A1%8C%E8%A8%98%E9%8C%B2)

Plugin を読み込んだ実セッションでの依頼からマージまでの通し検証、Codex の Sandbox 内での読み込みと Hook 実行、Claude Code の実セッションでの Skill と Hook 実行は未検証です。Skill や Hook が作業成功率や介入時間に及ぼす効果は未測定です。[評価計画](docs/evaluation.md)

実行環境とリポジトリの運用資料は [Docker Sandboxes と MCP Gateway の導入・権限設定](docs/docker-sandboxes.md) · [依存・CI ポリシー](skills/autonomous-run/references/dependency-security.md) を参照してください。

開発者向けの資料は [設計の正本](docs/design.md) と [Loop の設計と図](docs/delivery-loop.md) を参照してください。
