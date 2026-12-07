# バックエンド テストコード作成ガイド (Backend Testing Guide)

このドキュメントでは、SyncTask バックエンド（Go / Gin / PostgreSQL / Supabase）における**単体テストおよび結合テストの基本方針・規約・実行手順**を解説します。

---

## テストの全体像と使い分け

SyncTask バックエンドでは、検証対象に応じて **単体テスト** と **結合テスト** の 2 種類を使い分けます。

| テスト分類 | 対象 | ビルドタグ | DB / 依存の扱い | 実行コマンド |
| :--- | :--- | :--- | :--- | :--- |
| **単体テスト (Unit)** | Handler / Service / Repository / Model / Util / Router | なし | `go-sqlmock`・モックで外部依存を遮断 | `go test ./...` |
| **結合テスト (Integration)** | Router → Handler → Service → Repository → PostgreSQL の全層 | `//go:build integration` | 実 PostgreSQL に接続し、HTTP 応答と DB 更新結果を検証 | `go test -tags=integration -count=1 -v ./...` |

---

## 必須事項

### 1. ファイル配置と命名規約
- **単体テストのファイル配置**: Go 標準規約に従い、テスト対象ファイルと同一ディレクトリに `<対象ファイル名>_test.go` として配置します。
- **結合テストのファイル配置**: `//go:build integration` を先頭に付与し、既存の非テスト `.go` ファイルがあるパッケージ（原則 `router/<機能名>_integration_test.go`）に配置します。
- **パッケージ宣言**: 原則としてテスト対象と同一パッケージ名（例: `package handler`, `package router`）を指定します。
- **テスト関数名**: `Test<関数名>` または `Test<関数名>_<シナリオ>`（結合テストは `Test<機能名>Integration`）
- **サブテスト名 (`t.Run`)**: 日本語で「`<分類>: <期待される結果>`」の形式で記述します。
  - 分類プレフィックス: `正常系:`, `異常系:`, `境界値:`, `準正常系:`

```go
func TestValidateTaskTitle(t *testing.T) {
	t.Run("正常系: 有効なタイトルの場合に検証を通過すること", func(t *testing.T) { ... })
	t.Run("異常系: 空文字の場合は ErrEmptyTitle を返すこと", func(t *testing.T) { ... })
	t.Run("境界値: 最大長 100 文字の場合に通過すること", func(t *testing.T) { ... })
}
```

### 2. Code-as-Docs の基本方針
SyncTask では**「コードとテスト自体が仕様書になる」**という方針を採用しています。
1. **実装コード**: GoDoc コメントに `@spec` を記載し、事前条件・事後条件・エラー仕様を明記する。
2. **テストコード**: `t.Run` のサブテスト名に `@spec` の各項目に対応する仕様文を日本語で記述する。

### 3. アサーション原則 (`require` vs `assert`)
- **`require` (即時中断)**: その後の検証でパニックを起こす可能性がある前提条件（`err == nil`、戻り値ポインタの非 nil、スライスの長さチェック、DB 接続・シード投入の成功等）。
- **`assert` (検証継続)**: 各プロパティ値・ステータスコード・ヘッダ・DB カラム値の比較。失敗しても以降のアサーションを継続して差分を可視化します。

```go
require.NoError(t, err)  // エラー時はここで中断
require.NotNil(t, res)   // nil の場合は中断
assert.Equal(t, 200, res.StatusCode)
assert.Equal(t, "ok", res.Status)
```

### 4. テストの独立性 (Isolation)
- 各テストケースは他のテストの実行順序や状態に依存してはなりません。
- グローバル変数や `gin.SetMode` を変更した場合は、`t.Cleanup` 等でテスト終了時に必ず元の状態に戻してください。
- 結合テストでは各サブテストの冒頭でシードデータを初期化し、先行テストの DB 更新が後続テストへ影響しないようにしてください。

### 5. 単体テストの実行コマンド

```bash
# バックエンドディレクトリ (backend/) で実行

# 全単体テストを実行（//go:build integration ファイルは除外される）
go test ./...

# 詳細な結果を表示 (Verbose)
go test -v ./...

# カバレッジを測定
go test -cover ./...
```

---

## 結合テスト (Integration Test)

実 PostgreSQL に対して HTTP リクエストを送信し、ステータスコード・ヘッダ・Cookie・DB レコードの更新結果（および非対象データへの非影響）を一貫して検証するテストです。

### 1. ファイル配置とビルドタグ

結合テストファイルの先頭には必ず `//go:build integration` を記述し、空行を 1 行挟んで `package` を宣言します。

```go
//go:build integration

package router
```

- **配置先の原則**: `router/<機能名>_integration_test.go`（実例: `router/logout_integration_test.go`）
  - 既存の非テスト `.go` ファイルが存在するパッケージに配置することで、通常の `go test ./...`（タグなし）がエラーなく単体テストのみを実行できます。
  - `router.SetupRouter` を循環参照なしで呼び出せるため、ルーティングから PostgreSQL までの全層を通して検証できます。

### 2. 事前準備（PostgreSQL 起動と環境変数）

結合テストの実行前に PostgreSQL コンテナを起動します（プロジェクトルートで実行）。

```bash
# DB コンテナのみ起動する場合（インプロセスサーバーで結合テストを実行）
docker compose up -d db

# バックエンドコンテナも含めて起動する場合（TEST_BASE_URL 指定での疎通検証）
docker compose up -d db backend
```

結合テストは以下の環境変数を参照します（未指定時は `config.Load()` のデフォルト値を使用）。

| 環境変数 | デフォルト値 | 用途 |
| :--- | :--- | :--- |
| `DB_HOST` | `localhost` | PostgreSQL ホスト名 |
| `DB_PORT` | `5432` | PostgreSQL ポート番号 |
| `DB_USER` | `synctask` | DB ユーザー名 |
| `DB_PASSWORD` | `synctask_pass` | DB パスワード |
| `DB_NAME` | `synctask_dev` | 接続先 DB 名 |
| `DB_SSLMODE` | `disable` | SSL モード（ローカル Docker PostgreSQL では `disable`） |
| `COOKIE_SECURE` | `false` | レスポンス Cookie の `Secure` 属性期待値およびルーター設定 |
| `TRUSTED_PROXIES` | *(空)* | 信頼済みプロキシ CIDR（カンマ区切り） |
| `TEST_BASE_URL` | *(空)* | 指定時はその稼働中サーバー（例: `http://localhost:8080`）へ送信。未指定時は `httptest.NewServer(SetupRouter(...))` を自動起動 |

### 3. テストデータ初期化（シードプロファイル）

結合テストの再現性と独立性を保つため、`db/seed` のプロファイル機能（`seed.RunProfile`）を用いて各サブテスト開始時にテストデータを初期化します。

- **Go 結合テスト内からの呼び出し**:
  ```go
  err := seed.RunProfile(ctx, database, seed.ProfileLogoutTest, true)
  require.NoError(t, err)
  ```
- **手動確認用 CLI コマンド**（`backend/` で実行）:
  ```bash
  go run ./cmd/seed --profile=logout-test --force
  ```
- **新しい機能向けのシードを追加する方針**:
  - 既存の `dev` プロファイル（`db/seed/seed.go` の `alice` / `bob` / `carol`）を壊さないよう、`db/seed/<機能名>_test_seed.go` に専用データセットと ID 定数を定義し、`seed.Profile` へプロファイルを追加します。
  - 初期値は「更新されたこと」と「更新されていないこと」の両方を判別できる値（例: カウンタを 1 以上、タイムスタンプを過去時刻）に設定します。

### 4. 結合テストの基本構成

実例として `router/logout_integration_test.go` の構成に従います。

1. **セットアップ**:
   - `gin.SetMode(gin.TestMode)` と `t.Cleanup` でのモード復元
   - `config.Load()` → `db.Migrate(cfg.DB)` → `db.Connect(cfg.DB)`（`t.Cleanup` で `Close`）
   - `TEST_BASE_URL` 未指定時は `httptest.NewServer(SetupRouter(database, ...))` を起動
2. **各サブテスト (`t.Run`) の流れ**:
   - シードを `force=true` で再投入して DB を初期状態にリセット
   - 実行前の DB スナップショットを取得（対象レコードと非対象レコードの両方）
   - 実 HTTP リクエストを送信
   - HTTP ステータス・レスポンスボディ・セキュリティヘッダ・`Set-Cookie` 属性を検証
   - 実行後の DB 状態を取得し、期待どおりの更新および他データへの非影響を検証

### 5. 結合テストの実行コマンド

`backend/` ディレクトリで実行します。DB の実状態に依存するため、Go のテストキャッシュを無効化する **`-count=1`** の付与を推奨します。

```bash
# 全結合テストを実行（インプロセスサーバー + 実 PostgreSQL）
go test -tags=integration -count=1 -v ./...

# 特定の結合テストのみ実行（例: ログアウト）
go test -tags=integration -count=1 -v ./router -run TestLogoutIntegration

# 起動中の Docker backend コンテナに対して実 HTTP リクエストを送信して実行
TEST_BASE_URL=http://localhost:8080 go test -tags=integration -count=1 -v ./router -run TestLogoutIntegration

# DB なし環境で結合テストのコンパイルのみ検証
go test -tags=integration -run=^$ ./...
```

### 6. 注意事項・トラブルシューティング

- **本番・共有 DB での実行厳禁**: `seed.RunProfile(..., true)` は `TASK` / `LOGIN_SESSION` / `LOGIN_ACCOUNT` を全件削除してから再投入します。ローカル開発・テスト専用の PostgreSQL 以外に対して絶対に実行しないでください。
- **`connection refused` が発生する場合**: PostgreSQL コンテナが起動しているか（`docker compose ps`）、および `DB_HOST` / `DB_PORT` が一致しているかを確認してください。
- **SSL 関連の接続エラーが発生する場合**: ローカル Docker PostgreSQL は SSL 無効のため `DB_SSLMODE=disable` を指定してください。
- **`TEST_BASE_URL` 指定時に Cookie の `Secure` 検証が失敗する場合**: 起動中サーバー側の `COOKIE_SECURE` と、テスト実行シェルの `COOKIE_SECURE` 環境変数を揃えてください。
