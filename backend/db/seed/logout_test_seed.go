package seed

import "time"

const (
	// LogoutTestActiveUserID は期限内セッション検証用ユーザー (logoutActive) の USER_ID です。
	LogoutTestActiveUserID = "018f47a2-9c3d-7abc-8def-100000000001"
	// LogoutTestExpiredUserID は期限切れセッション検証用ユーザー (logoutExpired) の USER_ID です。
	LogoutTestExpiredUserID = "018f47a2-9c3d-7abc-8def-100000000002"

	// LogoutTestActiveSessionPrimaryID は期限内ログアウトおよび冪等性確認の対象 SESSION_ID です。
	LogoutTestActiveSessionPrimaryID = "00000000-0000-4000-8000-100000000011"
	// LogoutTestActiveSessionSecondaryID は同一ユーザーの別セッション非破壊確認用 SESSION_ID です。
	LogoutTestActiveSessionSecondaryID = "00000000-0000-4000-8000-100000000012"
	// LogoutTestExpiredSessionID は期限切れログアウト検証の対象 SESSION_ID です。
	LogoutTestExpiredSessionID = "00000000-0000-4000-8000-100000000021"
)

var (
	logoutReauthLastFailedOffset = -10 * time.Minute
	logoutActiveExpiresOffset    = 24 * time.Hour
	logoutExpiredExpiresOffset   = -1 * time.Hour
)

// logoutTestUsers はログアウト結合テスト用のユーザー定義です。
// 再認証リセットの有無およびログイン失敗回数の非影響を確認できるよう、初期値を設定しています。
var logoutTestUsers = []SeedUser{
	{
		UserID:                 LogoutTestActiveUserID,
		UserName:               "logoutActive",
		Email:                  "logout-active@example.com",
		Password:               "Password123!",
		LoginFailedCount:       2,
		ReauthFailedCount:      3,
		ReauthLastFailedOffset: &logoutReauthLastFailedOffset,
	},
	{
		UserID:                 LogoutTestExpiredUserID,
		UserName:               "logoutExpired",
		Email:                  "logout-expired@example.com",
		Password:               "Password123!",
		LoginFailedCount:       2,
		ReauthFailedCount:      3,
		ReauthLastFailedOffset: &logoutReauthLastFailedOffset,
	},
}

// logoutTestSessions はログアウト結合テスト用のセッション定義です。
var logoutTestSessions = []SeedSession{
	{
		SessionID:     LogoutTestActiveSessionPrimaryID,
		UserID:        LogoutTestActiveUserID,
		UserAgent:     "logout-test (active primary)",
		ExpiresOffset: &logoutActiveExpiresOffset,
	},
	{
		SessionID:     LogoutTestActiveSessionSecondaryID,
		UserID:        LogoutTestActiveUserID,
		UserAgent:     "logout-test (active secondary)",
		ExpiresOffset: &logoutActiveExpiresOffset,
	},
	{
		SessionID:     LogoutTestExpiredSessionID,
		UserID:        LogoutTestExpiredUserID,
		UserAgent:     "logout-test (expired)",
		ExpiresOffset: &logoutExpiredExpiresOffset,
	},
}
