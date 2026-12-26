# プロンプトからマージまで

最初の増分では、エージェントがユーザーの意図を受入条件に落とし込み、設計・実装・テストを進めて PR を作ります。独立した CI は候補コミットを検証します。マージ権限を持つ実行環境は、対象ブランチとコミットを照合し、信頼したチェックが成功した場合に GitHub へ squash merge を要求します。詳細な契約と起動方法は [Plugin に同梱する手順](../skills/autonomous-run/references/delivery.md)を参照してください。

```mermaid
flowchart LR
    User["利用者: 目的・許可範囲"] --> Agent["エージェント: Skill・作業ブランチ"]
    Agent -->|候補コミットと根拠| Forge["GitHub: PR、Ruleset、マージ結果"]
    Forge -->|許可済みの PR を発見| Intake["信頼された引き渡し処理"]
    Intake -->|ベースと候補の SHA を固定| CI["独立 CI: 受入条件とチェック発行"]
    CI -->|対象コミットの証拠| Forge
    Merger["信頼された実行環境: マージ権限"] -->|対象・証拠の照合とマージ| Forge
    Forge -->|実装・図・検証結果| User
```

図はコンテナ相当の責任の分担です。GitHub のチェック発行主体は導入先で設定します。エージェントは作業ブランチと PR を扱い、独立した実行環境に渡す入力は明示されたリポジトリ、ベース、PR 番号、候補 SHA です。

```mermaid
stateDiagram-v2
    [*] --> Candidate: 意図と受入条件を特定
    Candidate --> Evidence: 許可済み PR を選び SHA を固定
    Evidence --> Candidate: 検証失敗または候補更新
    Evidence --> Eligible: 同一 SHA に必要なチェック成功
    Evidence --> Blocked: 権限・証拠・予算が不足
    Eligible --> Merged: GitHub が指定 SHA をマージ
    Eligible --> Evidence: ベースまたは候補が変化
    Eligible --> Blocked: GitHub がマージを拒否
    Merged --> [*]
    Blocked --> Evidence: ブロッカー解消
```

状態図は外部から観測する状態です。エージェントの設計・実装の順序は自由で、要求と設計の反復を妨げません。応答が途切れた場合は PR を読み直し、同じ SHA がすでにマージされたかを確かめます。図の根拠は [Skill の受入契約](../skills/autonomous-run/references/delivery.md)と [GitHub アダプター](../skills/autonomous-run/scripts/github_merge.py)です。

## この増分の設計判断

- **品質と自律性**。既存のホストがエージェントを動かし、追加コードはマージの判定と照会に集中させます。エージェントがテストを選び、独立した CI が合否を発行します。独立 CI の整備コストは導入先で発生します。
- **理解可能性**。成果物を理解するための図は正本への参照と一緒に残します。DDD ドメインモデルや Context Map は概念・責務が変わる場合に、C4 Context / Container / Component や状態機械は構造・振る舞いが変わる場合に選びます。
- **増分開発**。GitHub.com で、PR に対する Ruleset と Check Runs を使う構成を先に検証します。次の増分の候補は GitLab のアダプター、複数の承認済みタスクの処理、実リポジトリでの効果測定です。候補は [評価計画](evaluation.md)で比較できます。

## GitHub.com での実行記録

検証用の [PR #4](https://github.com/zawakichi/agentic-harness/pull/4) を使い、2026-12-26 に Plugin のマージ判定と GitHub の Ruleset を実環境で検証しました。[Ruleset](https://github.com/zawakichi/agentic-harness/rules/30559283) は `pilot/merge-base` を対象とし、PR 経由の変更、最新ベースでのチェック成功、発行元 App ID `15368` の `pilot-independent-acceptance` を要求します。

受入契約は「`pilot-result.txt` だけを追加し、内容は `ready` と改行」としました。候補とは別のブランチの検証ジョブが、固定されたベースと候補 SHA を GitHub API で読み取り、候補コードを実行せずに Check Run を発行しました。成功後は別のジョブが、固定された Plugin の版からマージ処理を実行しました。[パイロットのワークフロー](https://github.com/zawakichi/agentic-harness/blob/6a5f00ab1ec394153abae1d6fef3379dd1bf8598/.github/workflows/pilot-acceptance.yml)

| 条件 | 確認した結果 |
| --- | --- |
| チェック未発行の候補 `04af9e6` | マージ判定を停止 |
| 同じ候補に独立チェックが失敗を発行 | マージを拒否し、PR を開いたまま維持。[失敗時の実行](https://github.com/zawakichi/agentic-harness/actions/runs/51951057287) |
| 修正の push 後に古い SHA を指定 | head 不一致で拒否 |
| 修正した候補 `584818a` の独立チェックが成功 | `github-actions[bot]` が承認待ちなしで squash merge。結果は `01f1c78`。[成功時の実行](https://github.com/zawakichi/agentic-harness/actions/runs/51951142954) |
| 同じ SHA で再実行 | `already_merged` を返し、マージ済みの成果物を確認 |

パイロットでは運用者が候補 SHA を verifier ブランチに渡しました。その後の検証からマージまでは自動です。検証ジョブとマージジョブの許可を分けていますが、チェック発行元はこのリポジトリの GitHub Actions です。一般運用では、候補の作成者が変更できない検証ワークフローとチェック発行元を用意し、信頼された実行環境に候補を渡します。[導入条件](../skills/autonomous-run/references/delivery.md)

## PR からの自動引き渡し

[PR #5](https://github.com/zawakichi/agentic-harness/pull/5) で、PR の作成後に番号や SHA を手渡さずに、選定・検証・マージが完了することを確認しました。検証側が GitHub API を読み、あらかじめ許可された同一リポジトリの作業ブランチ、対象ブランチ、PR 作成者で候補を絞ります。候補とベースの SHA を独立検証に渡し、対象が変わった場合はマージ判定を止めます。

パイロットでは専用ブランチへの push で検証側を一度起動し、プラグインを含む信頼済みのコミットを使いました。受入条件を満たした候補 `a97441d` は `github-actions[bot]` が squash merge し、結果は `64b81be` でした。Ruleset の適用先は `pilot/handoff-base` です。定期運用では、同じ手順を保護されたワークフローのスケジュールから実行できます。[実行ログ](https://github.com/zawakichi/agentic-harness/actions/runs/51970356461) · [導入条件](../skills/autonomous-run/references/delivery.md#automatic-handoff-on-githubcom)
