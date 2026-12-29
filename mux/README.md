# amux

Agentic Harness を組み込んだターミナルプレクサです。Ghostty から `amux` を起動すると、8bit 風のワークスペースを表示します。セッションを切断しても、作業端末とエージェントは tmux に残ります。

## 起動

Go 1.22 以上と tmux 3.8 以上が必要です。Go の外部依存はありません。

```sh
cd mux  # agentic-harness のルートから
go build -trimpath -ldflags='-s -w' -o bin/amux .
```

作業ディレクトリから、ビルドした `amux` を `up` 付きで実行します。既定のセッション名は `work` で、`up my-project` のように名前を指定できます。

| 操作 | 動作 |
| --- | --- |
| `Ctrl+a` → `\|` / `-` | 左右 / 上下に分割 |
| `Ctrl+a` → `h` `j` `k` `l` | 左 / 下 / 上 / 右に移動 |
| `Ctrl+a` → `H` `J` `K` `L` | ペインをリサイズ |
| `Ctrl+a` → `[`、`v`、`y` | vi コピーモード、選択、コピー |
| `Ctrl+a` → `]` | tmux バッファから貼り付け |
| `Ctrl+a` → `c` | 新しい作業ウィンドウを開く |
| `Ctrl+a` → `z` | 選択中のペインを拡大・復帰 |
| `Ctrl+a` → `a` | Chief のウィンドウへ移動 |
| `Ctrl+a` → `d` | デタッチ |
| `Ctrl+a` → `?` | キー一覧を開く |
| `amux attach my-project` | 再接続 |
| `amux list` | セッション一覧 |
| `amux tmux <command>` | 同じサーバーで tmux コマンドを実行 |

`amux up -d my-project` はデタッチした状態で起動します。`-L name` をコマンドの前に付けると別のサーバーを使えます。通常の tmux とソケットが分かれているため、`amux tmux list-windows` のように操作できます。

## ワークスペース

左ペインにはそのウィンドウ内のエージェント名とペイン番号が表示されます。Codex、Claude Code、Gemini CLI、OpenCode、Aider、Copilot は作業ペインのプロセスから検出します。amux が起動した Chief は独自コマンドでも表示されます。検出対象は、対応 CLI と amux が管理する Chief です。

Chief のウィンドウでは、左ペインの上部に同じ tmux セッションの別ウィンドウで起動中の担当数を表示します。ウィンドウ番号と名前、作業票の依頼、担当ペイン番号とエージェント名をウィンドウごとに確認できます。作業票の依頼が空でも担当数に含まれ、`依頼未登録` と表示します。右ペインには Chief のウィンドウ自身の作業票が表示されます。

担当数は既存のエージェント一覧と同じく、作業ペインごとに検出したエージェントの種類を 1 件ずつ数えます。同じウィンドウの別ペインにいる担当は個別に数え、同じペイン内の同種のプロセスはまとめます。Chief のウィンドウ、別セッションにしか属さないウィンドウ、Chief が動くペイン、左右の表示ペイン、終了したペインやシェルだけのペインは集計の対象外です。リンクされたウィンドウが Chief のセッションにも属する場合は、そのセッションでのウィンドウ番号を使います。

表示中は約 1 秒ごとに、ウィンドウの追加・削除、エージェントの起動・終了、作業票の変更を反映します。横幅が狭い場合は日本語の文字幅を見込んで長い行を省略し、高さが足りない場合は収まる担当を先頭から表示します。残りの件数はスペースがあれば `ほか N 件` と表示します。

中央は作業端末です。分割した作業ペインも中央に残ります。右ペインはそのウィンドウの作業票です。左右ペインを閉じた場合は、`amux up` または `amux attach` で復帰します。

実行中のセッションに導入するには `amux up -d work` を実行します。開いているウィンドウに左右のペインが追加され、元の作業プロセスはそのまま使えます。拡大中のウィンドウは `Ctrl+a` → `z` で拡大を解除してから適用してください。

## 作業票

Chief が対象ウィンドウに依頼と完了条件を登録し、作業者が次の一手と確認待ちを更新します。`@3` は `amux tmux list-windows -F '#{window_id} #{window_name}'` で確認できるウィンドウ ID の例です。

```sh
# Chief のウィンドウから、割り振り先を指定
amux brief -t @3 --task '右ペインを作業票にする' --done '依頼と検証結果を再接続後も読める'

# 作業者のウィンドウから、現在の作業票を更新
amux brief --next '既存セッションで表示を確認' --blocked ''
amux brief check -label 'スモークテスト' -- ./tests/smoke.sh

# 省略されている行を含めて表示
amux brief
```

指定した項目だけを更新します。空文字を渡すとその項目が消えます。依頼の内容が変わると前の検証記録は消えます。amux の外から操作する場合は `-t` で対象を指定してください。`check` は指定されたコマンドを現在の作業ディレクトリで実行し、実際の終了コードと時刻を表示します。右ペインには、直近の作業ペインが開いている Git リポジトリのブランチ、変更件数、先頭数件のファイル名も表示されます。

作業票はウィンドウに保存されるため、デタッチと再接続をまたいで残ります。ウィンドウを閉じると作業票も終了します。

## Chief を自動起動する

`${XDG_CONFIG_HOME:-$HOME/.config}/amux/config.json` に使いたい起動コマンドを設定します。`-config /path/to/profile.json` で別プロファイルを選べます。`amux/config.json` がない場合は、旧設定の `harness-mux/config.json` を読み込みます。次の例の `command` は Codex 用です。Claude Code を使う場合は `adapters/claude.sh` を指定します。任意の対話 CLI やスクリプト、モデル選択の引数も指定できます。

```json
{
  "theme": "amux",
  "chief": {
    "command": ["/absolute/path/to/agentic-harness/mux/adapters/codex.sh"]
  }
}
```

`up` で新規セッションを作ると、最初のウィンドウで Chief が起動します。既存セッションでは動作中の Chief を再利用します。Chief が正常終了すると Chief のペインが閉じ、ほかの作業ペインがなければそのウィンドウも閉じます。失敗終了した場合は出力と終了ステータスが残り、`amux chief my-project` で明示的に再実行できます。起動コマンドが未設定なら最初のウィンドウはシェルになります。

同梱アダプターで起動した Chief は、最初の質問から日本語で応答するよう指示されます。同梱アダプターは [Chief の役割](chief.md) と [元の autonomous-run スキル](../skills/autonomous-run/SKILL.md) のパスをホストに渡します。Claude Code アダプターは元の Plugin も読み込みます。Codex で Plugin のフックも使う場合は [Agentic Harness のインストール手順](../README.md#インストール) を使います。エージェント CLI の認証と権限はホスト側の設定に従います。

Chief は同じセッションの別ウィンドウに調査・実装・検証を割り振り、Chief のウィンドウには判断と進捗を集約します。運用の正本は [Agentic Harness の Chief of Staff 手順](../skills/autonomous-run/SKILL.md#chief-of-staff-in-amux) です。

独自アダプターは `command` の引数とともに、以下の環境変数を受け取ります。実行ファイルは絶対パスか `PATH` 上の名前で指定できます。バイナリーをチェックアウトの外に置く場合は、設定に `"harness_dir": "/absolute/path/to/agentic-harness"` を追加します。

| 環境変数 | 内容 |
| --- | --- |
| `HARNESS_MUX_CHIEF_PROMPT` | 役割プロンプトのファイルパス |
| `HARNESS_MUX_HARNESS_SKILL` | `autonomous-run` スキルのファイルパス |
| `HARNESS_MUX_HARNESS_DIR` | Agentic Harness のルート |
| `HARNESS_MUX_SESSION` | 対象セッション名 |

## テーマと tmux.conf

既定の `theme: "amux"` は、Vim 風のキー設定と独自の8bitテーマ、3ペインのレイアウトを適用します。`-f /path/to/tmux.conf` を指定すると、サーバーの初回起動時にキーや色を上書きできます。

従来の表示を使うプロファイルには `ascii`、`powerline`、`off` を指定できます。これらはサーバーの初回起動時に `~/.tmux.conf`、`$XDG_CONFIG_HOME/tmux/tmux.conf`、`~/.config/tmux/tmux.conf` の順で最初に見つかった設定を読み込みます。`-f /dev/null` でユーザー設定を省略できます。テーマが異なるサーバーを同時に使うには `-L` でソケット名を分けます。既存テーマに Chief の状態を表示する書式は `#{E:@harness_mux_chief_format}` です。

## 設計

```mermaid
flowchart LR
    User[利用者] --> CLI[Go CLI]
    CLI -->|セッションとペインを操作| Engine[tmux サーバー]
    CLI -->|ウィンドウごとに作業票と検証結果を保存| Engine
    Engine -->|Chief 専用 PTY| Adapter[設定されたエージェント起動コマンド]
    Engine -->|左右の PTY| Panels[Go の表示部品]
    Panels -->|作業ペインと Chief の担当一覧を読む| Engine
    Panels -->|作業ディレクトリの変更状況を読む| Git[ローカル Git]
    Harness[Agentic Harness の役割とスキル] --> Adapter
    User -->|キー入力と画面| Engine
```

- **端末の状態**は tmux が管理します。ネイティブの設定処理とキー操作を使うことで、端末描画やプラグイン構文の互換性を tmux に委ねています。接続時に Go CLI は tmux クライアントへ置き換わります。
- **Chief の状態**はセッション内のペインに紐づきます。ペインが動作中なら再利用し、失敗終了の出力は同じペインに残ります。CLI の並行起動はサーバー単位で直列化します。ステータス描画は tmux の書式展開で行います。
- **左右ペインの描画**はウィンドウ単位の状態を読み取り、Go の表示部品で組み立てます。Chief の左ペインは、Chief に紐づくセッション内の別ウィンドウの作業ペインと作業票も読み取ります。3ペインの設定はセッションに紐づき、新しいウィンドウにも適用されます。
- **役割と実行環境**はアダプターで接続します。エージェントへの作業方針は元のスキルに置き、起動方法や引数は利用者が指定します。`chief.command` を変更すると、次に Chief を起動するときに新しいコマンドを使います。
- **権限**は OS ユーザーとエージェントホストに従います。ソケットは所有者専用のディレクトリに置きます。`tmux.conf` と `chief.command` は利用者の権限で動くため、信頼する設定を使ってください。[Agentic Harness の権限境界](../docs/design.md#強制できる境界)

## 検証

```sh
go vet ./...
go test ./...
./tests/smoke.sh
```

スモークテストは一時ソケットとローカルのテスト用コマンドで、設定読み込み、並行起動、既存プロセスの維持、ウィンドウごとの作業票と検証結果、Chief の担当一覧の集計と更新を確認します。tmux の設定とコマンドの参照先は [tmux マニュアル](https://man.openbsd.org/tmux.1) です。
