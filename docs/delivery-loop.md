# プロンプトからマージまで

最初の増分では、エージェントがユーザーの意図を受入条件に落とし込み、設計・実装・テストを進めて PR を作ります。独立した CI は候補コミットを検証します。マージ権限を持つ実行環境は、対象ブランチとコミットを照合し、信頼したチェックが成功した場合に GitHub へ squash merge を要求します。詳細な契約と起動方法は [Plugin に同梱する手順](../skills/autonomous-run/references/delivery.md)を参照してください。

```mermaid
flowchart LR
    User["利用者: 目的・許可範囲"] --> Agent["エージェント: Skill・作業ブランチ"]
    Agent -->|候補コミットと根拠| Forge["GitHub: PR、Ruleset、マージ結果"]
    Forge -->|候補と正本を検証| CI["独立 CI: 受入条件とチェック発行"]
    CI -->|対象コミットの証拠| Forge
    Merger["信頼された実行環境: マージ権限"] -->|対象・証拠の照合とマージ| Forge
    Forge -->|実装・図・検証結果| User
```

図はコンテナ相当の責任の分担です。GitHub のチェック発行主体は導入先で設定します。エージェントは作業ブランチと PR を扱い、独立した実行環境に渡す入力は明示されたリポジトリ、ベース、PR 番号、候補 SHA です。

```mermaid
stateDiagram-v2
    [*] --> Candidate: 意図と受入条件を特定
    Candidate --> Evidence: PR の候補 SHA を公開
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
- **増分開発**。GitHub.com で、PR に対する Ruleset と Check Runs を使う構成を先に検証します。次の増分の候補は GitLab のアダプター、独立 CI への自動ハンドオフ、実リポジトリでの効果測定です。候補は [評価計画](evaluation.md)で比較できます。
