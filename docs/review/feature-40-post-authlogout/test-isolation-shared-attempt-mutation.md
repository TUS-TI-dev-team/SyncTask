# テストフィクスチャの破壊的変更によるテストの独立性（Isolation）違反

- **Status**: Open
- **Severity**: Major
- **Created At**: 2026-11-30 18:47:45
- **Target Files**:
  - [logout_test.go](backend/repository/logout_test.go)

## 1. 問題の概要
`TestLogoutRepository_AttemptLogout` において、全サブテスト（`t.Run`）で単一のポインタ変数 `attempt`（`*model.LogoutAttempt`）を共有しており、一部のサブテスト内でそのフィールド（`attempt.SessionID` や `attempt.Now`）を直接書き換えているため、`backend/TESTING_GUIDE.md` の「4. テストの独立性 (Isolation)」に違反しています。

## 2. 詳細な指摘内容
- [logout_test.go](backend/repository/logout_test.go#L19-L22) で `attempt := &model.LogoutAttempt{...}` を定義し、すべての `t.Run` サブテストで同一のポインタを参照しています。
- 80行目（3つ目のサブテスト）で `attempt.SessionID = "dummySessionID"` と共有変数を書き換えています：
  ```go
  t.Run("準正常系: 存在しないセッションIDが送られてきた際に削除処理を行わずにnotfound ステータスを返すこと。", func(t *testing.T) {
      attempt.SessionID = "dummySessionID"
  ```
  これにより、以降のすべてのサブテスト（4つ目〜最後まで）において、サブテスト名が「`正常なセッションIDを取得時に...`」となっていても、実際には `"dummySessionID"` が使われ続けています。
- また、311〜312行目（最後のサブテスト）でも `attempt.Now = expiresAt`（かつ `time.Now()` の非決定的な時刻）に共有変数を直接書き換えています：
  ```go
  t.Run("境界値: 正常なセッションID を取得時にEXPIRES_AT = NOW の際に再認証のリセットを行わず,正常にcommit され完了ステータスを返すこと。", func(t *testing.T) {
      uid := "01a1e35b-31b3-77dd-a145-b3aba70603de"
      expiresAt := time.Now()
      attempt.Now = expiresAt
  ```
- `TESTING_GUIDE.md` の「4. テストの独立性 (Isolation): 各テストケースは他のテストの実行順序や状態に依存してはなりません」に反しており、サブテスト単体実行時と全体実行時で入力値が変わる状態になっています。

## 3. 推奨される修正案
各サブテスト内で独自の `model.LogoutAttempt` インスタンスを生成する（またはヘルパー関数・値コピー `localAttempt := *attempt` を用いる）ことで、サブテスト間の状態共有・副作用を排除してください。また、311行目の `time.Now()` も固定時刻 `now` を使用するように統一してください。

```go
newAttempt := func() *model.LogoutAttempt {
	return &model.LogoutAttempt{
		SessionID: "e81d3567-07fd-43b0-9f90-d465fbeed493",
		Now:       now,
	}
}
```
のように各 `t.Run` の先頭で新しい構造体を取得するか、変更が必要なサブテストでは新しい `&model.LogoutAttempt{...}` を作成して渡すように修正してください。
