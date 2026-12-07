//go:build integration

package router

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"synctask/backend/config"
	"synctask/backend/db"
	"synctask/backend/db/seed"
)

const (
	// logoutTestNonExistentSessionID は DB に存在しない UUIDv4 形式のセッション ID です。
	logoutTestNonExistentSessionID = "00000000-0000-4000-8000-100000000099"
	// logoutTestUUIDv7SessionID は UUIDv4 以外のバージョン (UUIDv7) のセッション ID です。
	logoutTestUUIDv7SessionID = "018f47a2-9c3d-7abc-8def-100000000099"
	// logoutTestInvalidFormatSessionID は UUID 形式でない不正文字列のセッション ID です。
	logoutTestInvalidFormatSessionID = "invalid-session-id"
)

type loginAccountState struct {
	UserID             string
	LoginFailedCount   int
	ReauthFailedCount  int
	ReauthLastFailedAt sql.NullTime
	UpdatedAt          time.Time
}

type logoutDBSnapshot struct {
	SessionCount int
	ActiveUser   loginAccountState
	ExpiredUser  loginAccountState
}

// TestLogoutIntegration は POST /api/auth/logout の実 PostgreSQL を用いた結合テストです。
//
// 環境変数 TEST_BASE_URL が指定されている場合は稼働中のサーバー（例: http://localhost:8080）へ、
// 未指定の場合は SetupRouter を httptest.NewServer で起動してリクエストを送信します。
// DB 接続先は config.Load() と同じ環境変数 (DB_HOST / DB_PORT / DB_USER / DB_PASSWORD / DB_NAME / DB_SSLMODE) を使用します。
//
// @spec 期限内の有効な sid でログアウト時に 200・Cookie 削除・対象セッション削除・再認証カウントリセットが行われ LOGIN_FAILED_COUNT に影響しないこと
// @spec 同一ユーザーに複数セッションがある場合に対象 sid のみ削除され別セッションが残存すること
// @spec 削除済みの同じ sid を再送した際に冪等に 200・Cookie 削除が返り DB に副作用がないこと
// @spec 期限切れの sid でログアウト時に対象セッションは削除されるが再認証カウント・UPDATED_AT は変化しないこと
// @spec DB 未存在 UUIDv4・UUIDv7・非 UUID 文字列・Cookie なしのリクエストはいずれも 200・Cookie 削除となり DB に変化がないこと
func TestLogoutIntegration(t *testing.T) {
	previousMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(previousMode) })

	cfg := config.Load()
	require.NoError(t, db.Migrate(cfg.DB), "DB マイグレーションに失敗しました。PostgreSQL が起動しているか確認してください")

	database, err := db.Connect(cfg.DB)
	require.NoError(t, err, "PostgreSQL への接続に失敗しました")
	t.Cleanup(func() {
		_ = database.Close()
	})

	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TEST_BASE_URL")), "/")
	if baseURL == "" {
		engine := SetupRouter(database, Options{
			CookieSecure:   cfg.CookieSecure,
			TrustedProxies: cfg.TrustedProxies,
		})
		server := httptest.NewServer(engine)
		t.Cleanup(server.Close)
		baseURL = server.URL
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	t.Run("正常系: 期限内の有効な sid でログアウトした際に 200 と Cookie 削除が返り、対象セッション削除と再認証カウントのリセットが行われ LOGIN_FAILED_COUNT に影響しないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		before := captureLogoutDBSnapshot(t, database)
		require.Equal(t, 3, before.SessionCount)
		require.Equal(t, 3, before.ActiveUser.ReauthFailedCount)
		require.True(t, before.ActiveUser.ReauthLastFailedAt.Valid)
		require.Equal(t, 2, before.ActiveUser.LoginFailedCount)

		resp, body := postLogoutRequest(t, client, baseURL, seed.LogoutTestActiveSessionPrimaryID, true)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		after := captureLogoutDBSnapshot(t, database)
		assert.False(t, sessionExists(t, database, seed.LogoutTestActiveSessionPrimaryID), "対象セッションが削除されていること")
		assert.Equal(t, 0, after.ActiveUser.ReauthFailedCount, "REAUTH_FAILED_COUNT が 0 にリセットされること")
		assert.False(t, after.ActiveUser.ReauthLastFailedAt.Valid, "REAUTH_LAST_FAILED_AT が NULL にリセットされること")
		assert.True(t, after.ActiveUser.UpdatedAt.After(before.ActiveUser.UpdatedAt), "UPDATED_AT が更新されること")
		assert.Equal(t, before.ActiveUser.LoginFailedCount, after.ActiveUser.LoginFailedCount, "LOGIN_FAILED_COUNT が巻き添えで変化しないこと")

		assertAccountStateUnchanged(t, before.ExpiredUser, after.ExpiredUser)
		assert.True(t, sessionExists(t, database, seed.LogoutTestExpiredSessionID), "他ユーザーのセッションが影響を受けないこと")
	})

	t.Run("正常系: 同一ユーザーに複数セッションがある状態で片方をログアウトした際に対象 sid のみ削除され別セッションが残存すること", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		require.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionPrimaryID))
		require.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionSecondaryID))

		resp, body := postLogoutRequest(t, client, baseURL, seed.LogoutTestActiveSessionPrimaryID, true)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		assert.False(t, sessionExists(t, database, seed.LogoutTestActiveSessionPrimaryID), "ログアウト対象のプライマリセッションが削除されること")
		assert.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionSecondaryID), "同一ユーザーの別セッションが削除されず残存すること")
		assert.Equal(t, 2, countLoginSessions(t, database), "LOGIN_SESSION の件数が 3 件から 2 件になること")
	})

	t.Run("準正常系: 削除済みの同じ sid で 2 回連続ログアウトした際に冪等に 200 と Cookie 削除が返り、2 回目で DB に副作用がないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)

		firstResp, firstBody := postLogoutRequest(t, client, baseURL, seed.LogoutTestActiveSessionPrimaryID, true)
		assertLogoutSuccessResponse(t, firstResp, firstBody, cfg.CookieSecure)
		require.False(t, sessionExists(t, database, seed.LogoutTestActiveSessionPrimaryID))

		afterFirst := captureLogoutDBSnapshot(t, database)

		secondResp, secondBody := postLogoutRequest(t, client, baseURL, seed.LogoutTestActiveSessionPrimaryID, true)
		assertLogoutSuccessResponse(t, secondResp, secondBody, cfg.CookieSecure)

		afterSecond := captureLogoutDBSnapshot(t, database)
		assertDBSnapshotUnchanged(t, afterFirst, afterSecond)
		assert.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionSecondaryID), "残存セッションが 2 回目のログアウトでも影響を受けないこと")
		assert.True(t, sessionExists(t, database, seed.LogoutTestExpiredSessionID), "他ユーザーセッションが 2 回目のログアウトでも影響を受けないこと")
	})

	t.Run("準正常系: 期限切れの sid でログアウトした際に 200 と Cookie 削除が返り、対象セッションは削除されるが再認証カウントはリセットされないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		before := captureLogoutDBSnapshot(t, database)
		require.Equal(t, 3, before.ExpiredUser.ReauthFailedCount)
		require.True(t, before.ExpiredUser.ReauthLastFailedAt.Valid)
		require.Equal(t, 2, before.ExpiredUser.LoginFailedCount)

		resp, body := postLogoutRequest(t, client, baseURL, seed.LogoutTestExpiredSessionID, true)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		after := captureLogoutDBSnapshot(t, database)
		assert.False(t, sessionExists(t, database, seed.LogoutTestExpiredSessionID), "期限切れセッションは削除されること")
		assert.Equal(t, 2, after.SessionCount, "LOGIN_SESSION の件数が 3 件から 2 件になること")
		assertAccountStateUnchanged(t, before.ExpiredUser, after.ExpiredUser)
		assertAccountStateUnchanged(t, before.ActiveUser, after.ActiveUser)
		assert.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionPrimaryID), "他ユーザーの有効セッション (primary) が残存すること")
		assert.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionSecondaryID), "他ユーザーの有効セッション (secondary) が残存すること")
	})

	t.Run("準正常系: DB に存在しない UUIDv4 の sid でログアウトした際に 200 と Cookie 削除が返り、DB に変化がないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		before := captureLogoutDBSnapshot(t, database)

		resp, body := postLogoutRequest(t, client, baseURL, logoutTestNonExistentSessionID, true)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		after := captureLogoutDBSnapshot(t, database)
		assertDBSnapshotUnchanged(t, before, after)
		assertAllSeedSessionsExist(t, database)
	})

	t.Run("準正常系: UUIDv7 形式の sid でログアウトした際に 200 と Cookie 削除が返り、DB に変化がないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		before := captureLogoutDBSnapshot(t, database)

		resp, body := postLogoutRequest(t, client, baseURL, logoutTestUUIDv7SessionID, true)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		after := captureLogoutDBSnapshot(t, database)
		assertDBSnapshotUnchanged(t, before, after)
		assertAllSeedSessionsExist(t, database)
	})

	t.Run("準正常系: UUID 形式でない不正文字列の sid でログアウトした際に DB 型エラーを起こさず 200 と Cookie 削除が返り、DB に変化がないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		before := captureLogoutDBSnapshot(t, database)

		resp, body := postLogoutRequest(t, client, baseURL, logoutTestInvalidFormatSessionID, true)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		after := captureLogoutDBSnapshot(t, database)
		assertDBSnapshotUnchanged(t, before, after)
		assertAllSeedSessionsExist(t, database)
	})

	t.Run("準正常系: sid Cookie なしのリクエストでログアウトした際に 200 と Cookie 削除が返り、DB に変化がないこと", func(t *testing.T) {
		resetLogoutTestSeed(t, database)
		before := captureLogoutDBSnapshot(t, database)

		resp, body := postLogoutRequest(t, client, baseURL, "", false)
		assertLogoutSuccessResponse(t, resp, body, cfg.CookieSecure)

		after := captureLogoutDBSnapshot(t, database)
		assertDBSnapshotUnchanged(t, before, after)
		assertAllSeedSessionsExist(t, database)
	})
}

func resetLogoutTestSeed(t *testing.T, database *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := seed.RunProfile(ctx, database, seed.ProfileLogoutTest, true)
	require.NoError(t, err, "logout-test シードデータの投入に失敗しました")
}

func postLogoutRequest(t *testing.T, client *http.Client, baseURL, sessionID string, withCookie bool) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/auth/logout", nil)
	require.NoError(t, err)
	if withCookie {
		req.AddCookie(&http.Cookie{
			Name:  "sync_task_sid",
			Value: sessionID,
		})
	}

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(rawBody)
}

func assertLogoutSuccessResponse(t *testing.T, resp *http.Response, body string, wantCookieSecure bool) {
	t.Helper()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, body, "成功レスポンスはボディなしであること")

	assert.Equal(t, "no-store, no-cache, must-revalidate", resp.Header.Get("Cache-Control"))
	assert.Equal(t, "no-cache", resp.Header.Get("Pragma"))
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", resp.Header.Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", resp.Header.Get("Referrer-Policy"))
	if wantCookieSecure {
		assert.Equal(t, "max-age=31536000; includeSubDomains", resp.Header.Get("Strict-Transport-Security"))
	}

	cookies := resp.Cookies()
	require.Len(t, cookies, 2, "sync_task_sid と XSRF-TOKEN の 2 つの削除 Cookie が返ること")

	sessionCookie := findCookieByName(t, cookies, "sync_task_sid")
	assert.Equal(t, "", sessionCookie.Value)
	assert.Equal(t, "/", sessionCookie.Path)
	assert.Equal(t, -1, sessionCookie.MaxAge, "Max-Age=0 で即時削除指定されること")
	assert.True(t, sessionCookie.HttpOnly)
	assert.Equal(t, wantCookieSecure, sessionCookie.Secure)
	assert.Equal(t, http.SameSiteLaxMode, sessionCookie.SameSite)

	csrfCookie := findCookieByName(t, cookies, "XSRF-TOKEN")
	assert.Equal(t, "", csrfCookie.Value)
	assert.Equal(t, "/", csrfCookie.Path)
	assert.Equal(t, -1, csrfCookie.MaxAge, "Max-Age=0 で即時削除指定されること")
	assert.False(t, csrfCookie.HttpOnly)
	assert.Equal(t, wantCookieSecure, csrfCookie.Secure)
	assert.Equal(t, http.SameSiteLaxMode, csrfCookie.SameSite)
}

func findCookieByName(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	require.FailNowf(t, "cookie not found", "Set-Cookie に %q が含まれていません", name)
	return nil
}

func captureLogoutDBSnapshot(t *testing.T, database *sql.DB) logoutDBSnapshot {
	t.Helper()
	return logoutDBSnapshot{
		SessionCount: countLoginSessions(t, database),
		ActiveUser:   fetchLoginAccountState(t, database, seed.LogoutTestActiveUserID),
		ExpiredUser:  fetchLoginAccountState(t, database, seed.LogoutTestExpiredUserID),
	}
}

func fetchLoginAccountState(t *testing.T, database *sql.DB, userID string) loginAccountState {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var state loginAccountState
	err := database.QueryRowContext(ctx, `
		SELECT USER_ID, LOGIN_FAILED_COUNT, REAUTH_FAILED_COUNT, REAUTH_LAST_FAILED_AT, UPDATED_AT
		FROM LOGIN_ACCOUNT
		WHERE USER_ID = $1
	`, userID).Scan(
		&state.UserID,
		&state.LoginFailedCount,
		&state.ReauthFailedCount,
		&state.ReauthLastFailedAt,
		&state.UpdatedAt,
	)
	require.NoError(t, err, "LOGIN_ACCOUNT の取得に失敗しました (userID=%s)", userID)
	return state
}

func sessionExists(t *testing.T, database *sql.DB, sessionID string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var exists bool
	err := database.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM LOGIN_SESSION WHERE SESSION_ID = $1)
	`, sessionID).Scan(&exists)
	require.NoError(t, err, "LOGIN_SESSION の存在確認に失敗しました (sessionID=%s)", sessionID)
	return exists
}

func countLoginSessions(t *testing.T, database *sql.DB) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var count int
	err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM LOGIN_SESSION`).Scan(&count)
	require.NoError(t, err, "LOGIN_SESSION の件数取得に失敗しました")
	return count
}

func assertAccountStateUnchanged(t *testing.T, before, after loginAccountState) {
	t.Helper()
	assert.Equal(t, before.UserID, after.UserID)
	assert.Equal(t, before.LoginFailedCount, after.LoginFailedCount, "LOGIN_FAILED_COUNT が変化していないこと")
	assert.Equal(t, before.ReauthFailedCount, after.ReauthFailedCount, "REAUTH_FAILED_COUNT が変化していないこと")
	assert.Equal(t, before.ReauthLastFailedAt.Valid, after.ReauthLastFailedAt.Valid, "REAUTH_LAST_FAILED_AT の NULL 状態が変化していないこと")
	if before.ReauthLastFailedAt.Valid && after.ReauthLastFailedAt.Valid {
		assert.True(t, before.ReauthLastFailedAt.Time.Equal(after.ReauthLastFailedAt.Time), "REAUTH_LAST_FAILED_AT の時刻が変化していないこと")
	}
	assert.True(t, before.UpdatedAt.Equal(after.UpdatedAt), "UPDATED_AT が変化していないこと")
}

func assertDBSnapshotUnchanged(t *testing.T, before, after logoutDBSnapshot) {
	t.Helper()
	assert.Equal(t, before.SessionCount, after.SessionCount, "LOGIN_SESSION の件数が変化していないこと")
	assertAccountStateUnchanged(t, before.ActiveUser, after.ActiveUser)
	assertAccountStateUnchanged(t, before.ExpiredUser, after.ExpiredUser)
}

func assertAllSeedSessionsExist(t *testing.T, database *sql.DB) {
	t.Helper()
	assert.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionPrimaryID), "active primary セッションが残存していること")
	assert.True(t, sessionExists(t, database, seed.LogoutTestActiveSessionSecondaryID), "active secondary セッションが残存していること")
	assert.True(t, sessionExists(t, database, seed.LogoutTestExpiredSessionID), "expired セッションが残存していること")
}
