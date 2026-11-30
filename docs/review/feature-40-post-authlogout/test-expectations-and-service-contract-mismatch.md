# テストケースの意図（コミット失敗時・キャンセル時）と sqlmock 期待値設定の不整合

- **Status**: Open
- **Severity**: Medium
- **Created At**: 2026-11-30 18:47:45
- **Target Files**:
  - [logout_test.go](backend/repository/logout_test.go)
  - [logout.go](backend/repository/logout.go)

## 1. 問題の概要
`TestLogoutRepository_AttemptLogout` 内の複数の異常系テストケースにおいて、サブテスト名が主張している仕様や検証意図と、`sqlmock` の期待値設定および実装の挙動が一致していません。

## 2. 詳細な指摘内容
1. **コミット失敗時のロールバック検証の不整合** ([logout_test.go](backend/repository/logout_test.go#L230-L259))
   - サブテスト名は「`異常系: 正常なセッションID 取得時に commit にて未知のエラーが発生した際にdb エラーを返しロールバックを行うこと。`」となっています。
   - 実装（[logout.go](backend/repository/logout.go#L34-L38) および L62-64）では、`tx.Commit()` がエラーを返した場合も `err != nil` となるため、`defer` 内で `tx.Rollback()` が呼ばれます。
   - しかし、テスト側では `mock.ExpectCommit().WillReturnError(commitErr)` のみが設定されており、`mock.ExpectRollback()` が設定されていません（`database/sql` の仕様上、`Commit()` 実行後は `tx.done` がセットされるため `tx.Rollback()` はドライバ層まで到達せず `sql.ErrTxDone` を返して無視されます）。
   - そのため、実際にドライバ層でロールバックが実行されるわけではなく、サブテスト名と実際の検証内容に乖離があります。

2. **存在しないセッションID（`sql.ErrNoRows`）時の戻り値エラーの意図** ([logout_test.go](backend/repository/logout_test.go#L79-L101))
   - サブテスト「`準正常系: 存在しないセッションIDが送られてきた際に削除処理を行わずにnotfound ステータスを返すこと。`」では、DB から `sql.ErrNoRows` が返されたケースをテストしています。
   - しかし、[logout.go](backend/repository/logout.go#L41-L48) の実装では、`selectLoginUserID` が `sql.ErrNoRows` を握りつぶして空の `sql.NullString{}` を返した後、46行目の `uuid.Parse(uid.String)` で空文字 `""` をパースして `invalid UUID length: 0` エラーを生成し、それを `AttemptLogout` の `err` として返しています。
   - テスト（96〜97行目）でも `require.Error(t, err)` / `assert.ErrorContains(t, err, "invalid UUID")` を期待していますが、「セッションが存在しない（`sql.ErrNoRows`）」という準正常系において UUID パースエラーを返すのは不自然であり、本来は `!uid.Valid` を先に判定して `err == nil`（または明示的なエラーなし）で `LogoutStatusNotFound` を返すべきか、少なくとも `uid.Valid == false` と `uid.String` が不正UUIDのケースを区別すべきです（なお、[service/logout_test.go](backend/service/logout_test.go#L125-L133) では `LogoutStatusNotFound` 時に `err == nil` が返る想定でモックが組まれており、Repository のテストと Service のテストで契約が食い違っています）。

## 3. 推奨される修正案
1. **存在しないセッションID（`sql.ErrNoRows`）の扱いと Service 層との契約統一**:
   - `service/logout_test.go` の期待値（`Status: model.LogoutStatusNotFound, err: nil`）と一致させるため、`repository/logout.go` で `!uid.Valid`（レコード不在）の場合は `return &model.LogoutAttemptResult{Status: model.LogoutStatusNotFound}, nil`（なおトランザクションは `defer` または明示的に `Rollback()` する）とするか、Repository の契約に合わせてテスト期待値を整理してください。
2. **コミット失敗時のサブテスト名の修正**:
   - `Commit()` 失敗時は `database/sql` によりトランザクションが既に終了しているため、サブテスト名を「`異常系: 正常なセッションID取得時にcommitにて未知のエラーが発生した際にdbエラーステータスを返すこと`」のように実態に即した記述へ修正してください。
