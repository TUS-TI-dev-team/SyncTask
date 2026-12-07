// Package seed は開発時および結合テスト用のシードデータを提供します。
//
// @spec シード: プロファイル別 (dev / logout-test) に開発・テスト用データを冪等に投入できること
package seed

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"synctask/backend/util"
)

// Profile は投入するシードデータのプロファイルを表します。
type Profile string

const (
	// ProfileDev は通常の開発用シードデータです。
	ProfileDev Profile = "dev"
	// ProfileLogoutTest はログアウト結合テスト用シードデータです。
	ProfileLogoutTest Profile = "logout-test"
)

// SeedUser はシード投入するユーザー (LOGIN_ACCOUNT) の定義です。
type SeedUser struct {
	UserID                 string
	UserName               string
	Email                  string
	Password               string         // 平文パスワード (投入時に bcrypt ハッシュ化)
	LoginFailedCount       int            // ログイン失敗回数 (デフォルト 0)
	ReauthFailedCount      int            // 再認証失敗回数 (デフォルト 0)
	ReauthLastFailedOffset *time.Duration // 現在時刻からの再認証最終失敗オフセット (nil は NULL)
}

// SeedTask はシード投入するタスク (TASK) の定義です。
type SeedTask struct {
	TaskID    string
	UserID    string // SeedUser.UserID
	Title     string
	Comment   string
	Priority  string // low / medium / high
	Status    string // not_started / in_progress / completed
	IsPinned  bool
	DueOffset *time.Duration // 現在時刻からの相対期限 (nil は期限なし)
}

// SeedSession はシード投入するログインセッション (LOGIN_SESSION) の定義です。
type SeedSession struct {
	SessionID     string
	UserID        string         // SeedUser.UserID
	UserAgent     string
	ExpiresOffset *time.Duration // 現在時刻からの相対有効期限 (nil は +30日)
}

// users はシード対象ユーザーの一覧です。
// パスワードはすべて開発用の固定値 "Password123!" です。
var users = []SeedUser{
	{
		UserID:   "018f47a2-9c3d-7abc-8def-000000000001",
		UserName: "alice",
		Email:    "alice@example.com",
		Password: "Password123!",
	},
	{
		UserID:   "018f47a2-9c3d-7abc-8def-000000000002",
		UserName: "bob",
		Email:    "bob@example.com",
		Password: "Password123!",
	},
	{
		UserID:   "018f47a2-9c3d-7abc-8def-000000000003",
		UserName: "carol",
		Email:    "carol@example.com",
		Password: "Password123!",
	},
}

var (
	tenDays  = 10 * 24 * time.Hour
	oneDay   = 24 * time.Hour
	threeDay = 3 * 24 * time.Hour
)

// tasks はシード対象タスクの一覧です。
// SEARCH_TEXT は投入時に util.NormalizeSearchText で生成します。
var tasks = []SeedTask{
	// --- alice ---
	{
		TaskID:    "018f47a2-9c3d-7abc-8def-000000000101",
		UserID:    "018f47a2-9c3d-7abc-8def-000000000001",
		Title:     "四半期レポートの作成",
		Comment:   "上司への提出用。売上データをまとめる",
		Priority:  "high",
		Status:    "in_progress",
		IsPinned:  true,
		DueOffset: &threeDay,
	},
	{
		TaskID:   "018f47a2-9c3d-7abc-8def-000000000102",
		UserID:   "018f47a2-9c3d-7abc-8def-000000000001",
		Title:    "チームMTGの議事録まとめ",
		Priority: "medium",
		Status:   "not_started",
	},
	{
		TaskID:   "018f47a2-9c3d-7abc-8def-000000000103",
		UserID:   "018f47a2-9c3d-7abc-8def-000000000001",
		Title:    "Blog article draft",
		Comment:  "Tech blog for next release",
		Priority: "low",
		Status:   "not_started",
	},
	{
		TaskID:   "018f47a2-9c3d-7abc-8def-000000000104",
		UserID:   "018f47a2-9c3d-7abc-8def-000000000001",
		Title:    "経費精算",
		Priority: "medium",
		Status:   "completed",
	},
	{
		TaskID:    "018f47a2-9c3d-7abc-8def-000000000105",
		UserID:    "018f47a2-9c3d-7abc-8def-000000000001",
		Title:     "本番リリース手順書レビュー",
		Comment:   "インフラチームと共有する",
		Priority:  "high",
		Status:    "not_started",
		DueOffset: &oneDay,
	},
	// --- bob ---
	{
		TaskID:    "018f47a2-9c3d-7abc-8def-000000000201",
		UserID:    "018f47a2-9c3d-7abc-8def-000000000002",
		Title:     "新機能の設計レビュー",
		Priority:  "high",
		Status:    "in_progress",
		IsPinned:  true,
		DueOffset: &tenDays,
	},
	{
		TaskID:   "018f47a2-9c3d-7abc-8def-000000000202",
		UserID:   "018f47a2-9c3d-7abc-8def-000000000002",
		Title:    "バグチケットのトリアージ",
		Priority: "medium",
		Status:   "not_started",
	},
	{
		TaskID:   "018f47a2-9c3d-7abc-8def-000000000203",
		UserID:   "018f47a2-9c3d-7abc-8def-000000000002",
		Title:    "Weekly sync notes",
		Priority: "low",
		Status:   "completed",
	},
	// --- carol ---
	{
		TaskID:    "018f47a2-9c3d-7abc-8def-000000000301",
		UserID:    "018f47a2-9c3d-7abc-8def-000000000003",
		Title:     "請求書の確認", // 期限切れタスクのテスト用
		Priority:  "medium",
		Status:    "not_started",
		DueOffset: func() *time.Duration { d := -2 * 24 * time.Hour; return &d }(),
	},
}

// sessions はシード対象ログインセッションの一覧です。
// 有効なセッション Cookie を用いた API 動作テストに使用できます。
var sessions = []SeedSession{
	{
		SessionID: "00000000-0000-4000-8000-000000000011",
		UserID:    "018f47a2-9c3d-7abc-8def-000000000001",
		UserAgent: "seed-data (alice)",
	},
	{
		SessionID: "00000000-0000-4000-8000-000000000012",
		UserID:    "018f47a2-9c3d-7abc-8def-000000000002",
		UserAgent: "seed-data (bob)",
	},
}

type dataset struct {
	users    []SeedUser
	tasks    []SeedTask
	sessions []SeedSession
}

// ValidateProfile は指定されたプロファイル名が有効かを検証します。
//
// @spec 有効なプロファイル (dev / logout-test) は nil を返し、未定義のプロファイルはエラーを返すこと
func ValidateProfile(profile Profile) error {
	_, err := datasetForProfile(profile)
	return err
}

func datasetForProfile(profile Profile) (dataset, error) {
	switch profile {
	case ProfileDev:
		return dataset{
			users:    users,
			tasks:    tasks,
			sessions: sessions,
		}, nil
	case ProfileLogoutTest:
		return dataset{
			users:    logoutTestUsers,
			sessions: logoutTestSessions,
		}, nil
	default:
		return dataset{}, fmt.Errorf("unknown seed profile: %q (valid: %s, %s)", profile, ProfileDev, ProfileLogoutTest)
	}
}

// Run は開発用プロファイル (dev) のシードデータをデータベースに投入します。
//
//   - force=false の場合: 既存行と重複するものはスキップし、不足分のみ追加します (冪等)。
//   - force=true の場合: TASK / LOGIN_SESSION / LOGIN_ACCOUNT を全件削除してから再投入します。
//
// マイグレーションは呼び出し側で適用済みであることを前提とします。
func Run(ctx context.Context, database *sql.DB, force bool) error {
	return RunProfile(ctx, database, ProfileDev, force)
}

// RunProfile は指定されたプロファイルのシードデータをデータベースに投入します。
//
// @spec 未定義プロファイルの場合はDBトランザクションを開始せずエラーを返すこと
// @spec force=true の場合は対象テーブルを全削除した上でプロファイル定義データを単一トランザクションで投入すること
func RunProfile(ctx context.Context, database *sql.DB, profile Profile, force bool) error {
	ds, err := datasetForProfile(profile)
	if err != nil {
		return err
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if force {
		for _, stmt := range []string{
			`DELETE FROM TASK`,
			`DELETE FROM LOGIN_SESSION`,
			`DELETE FROM LOGIN_ACCOUNT`,
		} {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("failed to clear tables (force): %w", err)
			}
		}
	}

	now := time.Now()

	for i, u := range ds.users {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("failed to hash password for %s: %w", u.Email, err)
		}
		reauthLastFailedAt := any(nil)
		if u.ReauthLastFailedOffset != nil {
			reauthLastFailedAt = now.Add(*u.ReauthLastFailedOffset)
		}
		createdAt := now.Add(-time.Duration(len(ds.users)-i) * 24 * time.Hour)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO LOGIN_ACCOUNT (
				USER_ID, USER_NAME, EMAIL, PASSWORD_HASH,
				LOGIN_FAILED_COUNT, REAUTH_FAILED_COUNT, REAUTH_LAST_FAILED_AT,
				CREATED_AT, UPDATED_AT
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (USER_ID) DO NOTHING
		`, u.UserID, u.UserName, u.Email, string(hash), u.LoginFailedCount, u.ReauthFailedCount, reauthLastFailedAt, createdAt, createdAt); err != nil {
			return fmt.Errorf("failed to insert LOGIN_ACCOUNT %s: %w", u.Email, err)
		}
	}

	for i, t := range ds.tasks {
		due := any(nil)
		if t.DueOffset != nil {
			due = now.Add(*t.DueOffset)
		}
		createdAt := now.Add(-time.Duration(len(ds.tasks)-i) * time.Hour)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO TASK (TASK_ID, USER_ID, TITLE, PRIORITY, DUE_DATETIME, STATUS, IS_PINNED, COMMENT, SEARCH_TEXT, CREATED_AT, UPDATED_AT)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (TASK_ID) DO NOTHING
		`, t.TaskID, t.UserID, t.Title, t.Priority, due, t.Status, t.IsPinned, t.Comment, util.NormalizeSearchText(t.Title, t.Comment), createdAt, createdAt); err != nil {
			return fmt.Errorf("failed to insert TASK %s: %w", t.TaskID, err)
		}
	}

	defaultExpiresAt := now.Add(30 * 24 * time.Hour)
	for _, s := range ds.sessions {
		expiresAt := defaultExpiresAt
		if s.ExpiresOffset != nil {
			expiresAt = now.Add(*s.ExpiresOffset)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO LOGIN_SESSION (SESSION_ID, USER_ID, EXPIRES_AT, USER_AGENT, CREATED_AT)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (SESSION_ID) DO NOTHING
		`, s.SessionID, s.UserID, expiresAt, s.UserAgent, now); err != nil {
			return fmt.Errorf("failed to insert LOGIN_SESSION %s: %w", s.SessionID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit seed transaction: %w", err)
	}
	return nil
}
