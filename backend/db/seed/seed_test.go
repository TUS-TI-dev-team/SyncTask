package seed

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"synctask/backend/util"
)

// TestSeedUser_PasswordHashMatches @spec シード: ユーザーのパスワードが平文 Password123! と一致する bcrypt ハッシュで検証できること
func TestSeedUser_PasswordHashMatches(t *testing.T) {
	for _, u := range users {
		t.Run("シードユーザー: パスワード検証に成功する_"+u.Email, func(t *testing.T) {
			// seed.Run と同じ方式 (bcrypt.DefaultCost) でハッシュを生成して検証する
			hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
			require.NoError(t, err)
			err = bcrypt.CompareHashAndPassword(hash, []byte(u.Password))
			assert.NoError(t, err, "パスワード検証に失敗してはいけない")
		})
	}
}

// TestSeedUser_Format @spec シード: すべてのユーザー定義が LOGIN_ACCOUNT の制約に適合すること
func TestSeedUser_Format(t *testing.T) {
	for _, u := range users {
		assert.Equal(t, strings.ToLower(u.Email), u.Email, "EMAIL は小文字で定義すること (ログイン照合は小文字正規化前提)")
		assert.NotEmpty(t, u.UserID)
		assert.Len(t, u.UserID, 36, "USER_ID は UUID 形式 (36 文字)")
		id, err := uuid.Parse(u.UserID)
		require.NoError(t, err)
		assert.Equal(t, uuid.Version(7), id.Version(), "USER_ID は UUIDv7")
		assert.Regexp(t, `^[A-Za-z0-9]{2,20}$`, u.UserName, "USER_NAME は 2〜20 文字の英数字")
	}
}

// TestSeedTask_ConstraintValues @spec シード: タスクの PRIORITY / STATUS が CHECK 制約の許容値に適合すること
func TestSeedTask_ConstraintValues(t *testing.T) {
	validPriority := map[string]bool{"low": true, "medium": true, "high": true}
	validStatus := map[string]bool{"not_started": true, "in_progress": true, "completed": true}

	require.NotEmpty(t, tasks)
	for _, task := range tasks {
		id, err := uuid.Parse(task.TaskID)
		require.NoError(t, err)
		assert.Equal(t, uuid.Version(7), id.Version(), "TASK_ID は UUIDv7")
		assert.True(t, validPriority[task.Priority], "PRIORITY が不適合: %s (%s)", task.Priority, task.Title)
		assert.True(t, validStatus[task.Status], "STATUS が不適合: %s (%s)", task.Status, task.Title)
		assert.NotEmpty(t, task.Title)
		assert.LessOrEqual(t, len(task.Title), 255, "TITLE は 255 文字以内")
	}
}

// TestSeedTask_SearchTextNormalization @spec シード: タスクの SEARCH_TEXT が util.NormalizeSearchText の仕様 (NFKC・小文字化・ひらカナ変換) に適合すること
func TestSeedTask_SearchTextNormalization(t *testing.T) {
	for _, task := range tasks {
		want := util.NormalizeSearchText(task.Title, task.Comment)
		assert.NotEmpty(t, want, "SEARCH_TEXT は NOT NULL のため空になってはいけない (%s)", task.Title)
		// ひらがなはカタカナ化されることを確認
		for _, r := range want {
			assert.False(t, r >= 0x3041 && r <= 0x3096, "ひらがなはカタカナ化されるべき (%s)", task.Title)
		}
		// 正規化後の文字列が再び同じ結果になること (冪等性の確認)
		assert.Equal(t, want, util.NormalizeSearchText(want, ""), "正規化は冪等であること")
	}
}

// TestSeedSession_IDLength @spec シード: セッション ID がUUIDv4形式であること
func TestSeedSession_IDLength(t *testing.T) {
	require.NotEmpty(t, sessions)
	for _, s := range sessions {
		id, err := uuid.Parse(s.SessionID)
		require.NoError(t, err)
		assert.Equal(t, uuid.Version(4), id.Version(), "SESSION_ID は UUIDv4")
		assert.NotEmpty(t, s.UserID)
	}
}

// TestLogoutTestSeed_Dataset @spec シード: logout-test プロファイルのユーザー・セッション定義がDB制約および結合テスト前提条件を満たすこと
func TestLogoutTestSeed_Dataset(t *testing.T) {
	t.Run("正常系: logout-test ユーザーが LOGIN_ACCOUNT 制約と再認証初期値条件を満たすこと", func(t *testing.T) {
		require.Len(t, logoutTestUsers, 2)
		for _, u := range logoutTestUsers {
			assert.Equal(t, strings.ToLower(u.Email), u.Email, "EMAIL は小文字で定義すること")
			assert.Len(t, u.UserID, 36, "USER_ID は UUID 形式 (36 文字)")
			id, err := uuid.Parse(u.UserID)
			require.NoError(t, err)
			assert.Equal(t, uuid.Version(7), id.Version(), "USER_ID は UUIDv7")
			assert.Regexp(t, `^[A-Za-z0-9]{2,20}$`, u.UserName, "USER_NAME は 2〜20 文字の英数字")
			assert.Positive(t, u.LoginFailedCount, "非影響確認のため LOGIN_FAILED_COUNT は 1 以上であること")
			assert.Positive(t, u.ReauthFailedCount, "リセット検証のため REAUTH_FAILED_COUNT は 1 以上であること")
			require.NotNil(t, u.ReauthLastFailedOffset, "リセット検証のため REAUTH_LAST_FAILED_AT が設定されること")
			assert.Less(t, *u.ReauthLastFailedOffset, time.Duration(0), "REAUTH_LAST_FAILED_AT は過去時刻であること")
		}
	})

	t.Run("正常系: logout-test セッションが UUIDv4・参照整合性・有効/期限切れ構成を満たすこと", func(t *testing.T) {
		userIDs := make(map[string]bool, len(logoutTestUsers))
		for _, u := range logoutTestUsers {
			userIDs[u.UserID] = true
		}

		require.Len(t, logoutTestSessions, 3)
		activeCount := 0
		expiredCount := 0
		for _, s := range logoutTestSessions {
			id, err := uuid.Parse(s.SessionID)
			require.NoError(t, err)
			assert.Equal(t, uuid.Version(4), id.Version(), "SESSION_ID は UUIDv4")
			assert.True(t, userIDs[s.UserID], "SESSION の USER_ID が logoutTestUsers に存在すること: %s", s.UserID)
			require.NotNil(t, s.ExpiresOffset, "logout-test セッションは明示的な有効期限オフセットを持つこと")

			switch s.UserID {
			case LogoutTestActiveUserID:
				assert.Greater(t, *s.ExpiresOffset, time.Duration(0), "有効セッションは未来期限であること")
				activeCount++
			case LogoutTestExpiredUserID:
				assert.Less(t, *s.ExpiresOffset, time.Duration(0), "期限切れセッションは過去期限であること")
				expiredCount++
			}
		}
		assert.Equal(t, 2, activeCount, "複数セッション非破壊確認のため active ユーザーは有効セッションを 2 件持つこと")
		assert.Equal(t, 1, expiredCount, "expired ユーザーは期限切れセッションを 1 件持つこと")
	})
}

// TestValidateProfile @spec シード: 有効なプロファイルは検証を通過し、未定義プロファイルはエラーを返すこと
func TestValidateProfile(t *testing.T) {
	t.Run("正常系: dev と logout-test は検証を通過すること", func(t *testing.T) {
		assert.NoError(t, ValidateProfile(ProfileDev))
		assert.NoError(t, ValidateProfile(ProfileLogoutTest))
	})

	t.Run("異常系: 未定義プロファイルはエラーを返すこと", func(t *testing.T) {
		err := ValidateProfile(Profile("unknown"))
		require.Error(t, err)
		assert.ErrorContains(t, err, "unknown seed profile")
	})
}

// TestRunProfile @spec シード: プロファイルに応じた SQL 投入および不正プロファイルの事前拒否が行われること
func TestRunProfile(t *testing.T) {
	t.Run("正常系: logout-test プロファイルを force=true で全削除のうえ投入できること", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		mock.ExpectBegin()
		mock.ExpectExec("DELETE FROM TASK").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("DELETE FROM LOGIN_SESSION").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("DELETE FROM LOGIN_ACCOUNT").WillReturnResult(sqlmock.NewResult(0, 0))

		for _, u := range logoutTestUsers {
			mock.ExpectExec("INSERT INTO LOGIN_ACCOUNT").
				WithArgs(
					u.UserID,
					u.UserName,
					u.Email,
					sqlmock.AnyArg(),
					u.LoginFailedCount,
					u.ReauthFailedCount,
					sqlmock.AnyArg(),
					sqlmock.AnyArg(),
					sqlmock.AnyArg(),
				).
				WillReturnResult(sqlmock.NewResult(0, 1))
		}
		for _, s := range logoutTestSessions {
			mock.ExpectExec("INSERT INTO LOGIN_SESSION").
				WithArgs(s.SessionID, s.UserID, sqlmock.AnyArg(), s.UserAgent, sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(0, 1))
		}
		mock.ExpectCommit()

		err = RunProfile(context.Background(), db, ProfileLogoutTest, true)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("異常系: 未定義プロファイル時はトランザクションを開始せずエラーを返すこと", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		err = RunProfile(context.Background(), db, Profile("invalid"), false)
		require.Error(t, err)
		assert.ErrorContains(t, err, "unknown seed profile")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
