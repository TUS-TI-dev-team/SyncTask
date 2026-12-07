package service

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"synctask/backend/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockLoginSessionRepository struct {
	findBySessionID func(context.Context, string) (*model.FindBySessionIDResult, error)
}

func (m *mockLoginSessionRepository) FindBySessionID(ctx context.Context, ID string) (*model.FindBySessionIDResult, error) {
	return m.findBySessionID(ctx, ID)
}

type myError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *myError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func TestLoginSessionService_ValidateSession(t *testing.T) {
	sessionID := "00000000-0000-0000-0000-000000000000"
	userID := "018f47a2-9c3d-7abc-8def-000000000000"

	t.Run("正常系: SessionIDの有効性を確認し、UserIDとExpiresAtを返す", func(t *testing.T) {
		expirationDate := time.Date(2026, 8, 29, 12, 0, 0, 0, time.FixedZone("JST", 9*60*60))
		nowTime := expirationDate.Add(-1 * time.Hour) // 1 hour before expiration

		repo := &mockLoginSessionRepository{findBySessionID: func(ctx context.Context, ID string) (*model.FindBySessionIDResult, error) {
			assert.Equal(t, sessionID, ID)
			return &model.FindBySessionIDResult{UserID: userID, ExpiresAt: expirationDate}, nil
		}}

		svc := NewLoginSessionService(repo, LoginSessionDependencies{
			Now: func() time.Time { return nowTime },
		})

		got, err := svc.ValidateSession(context.Background(), sessionID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, userID, got.UserID)
		assert.Equal(t, expirationDate, got.ExpiresAt)
	})

	t.Run("異常系: データベースに該当セッション無し", func(t *testing.T) {
		expirationDate := time.Date(2026, 8, 29, 12, 0, 0, 0, time.FixedZone("JST", 9*60*60))
		nowTime := expirationDate.Add(-1 * time.Hour) // 1 hour before expiration

		repo := &mockLoginSessionRepository{findBySessionID: func(ctx context.Context, ID string) (*model.FindBySessionIDResult, error) {
			return nil, sql.ErrNoRows
		}}

		svc := NewLoginSessionService(repo, LoginSessionDependencies{
			Now: func() time.Time { return nowTime },
		})

		got, err := svc.ValidateSession(context.Background(), sessionID)
		require.Error(t, err)
		require.Nil(t, got)
		appError, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, 401, appError.StatusCode)
		assert.Equal(t, "UNAUTHORIZED", appError.Code)
		assert.Equal(t, "authentication failed", appError.Message)
		assert.Equal(t, []model.ErrorDetail{}, appError.Details)
	})

	t.Run("異常系: FindBySessionIDがエラー終了", func(t *testing.T) {
		expirationDate := time.Date(2026, 8, 29, 12, 0, 0, 0, time.FixedZone("JST", 9*60*60))
		nowTime := expirationDate.Add(-1 * time.Hour) // 1 hour before expiration

		repo := &mockLoginSessionRepository{findBySessionID: func(ctx context.Context, ID string) (*model.FindBySessionIDResult, error) {
			return nil, &myError{StatusCode: 500, Code: "INTERNAL_SERVER_ERROR", Message: "internal server error"}
		}}

		svc := NewLoginSessionService(repo, LoginSessionDependencies{
			Now: func() time.Time { return nowTime },
		})

		got, err := svc.ValidateSession(context.Background(), sessionID)
		require.Error(t, err)
		require.Nil(t, got)
		appError, ok := err.(*myError)
		require.True(t, ok)
		assert.Equal(t, 500, appError.StatusCode)
		assert.Equal(t, "INTERNAL_SERVER_ERROR", appError.Code)
		assert.Equal(t, "internal server error", appError.Message)
	})

	t.Run("異常系: セッション有効期限切れ", func(t *testing.T) {
		expirationDate := time.Date(2026, 8, 29, 12, 0, 0, 0, time.FixedZone("JST", 9*60*60))
		nowTime := expirationDate.Add(1 * time.Hour) // 1 hour after expiration

		repo := &mockLoginSessionRepository{findBySessionID: func(ctx context.Context, ID string) (*model.FindBySessionIDResult, error) {
			return &model.FindBySessionIDResult{UserID: userID, ExpiresAt: expirationDate}, nil
		}}

		svc := NewLoginSessionService(repo, LoginSessionDependencies{
			Now: func() time.Time { return nowTime },
		})

		got, err := svc.ValidateSession(context.Background(), sessionID)
		require.Error(t, err)
		require.Nil(t, got)
		appError, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, 401, appError.StatusCode)
		assert.Equal(t, "UNAUTHORIZED", appError.Code)
		assert.Equal(t, "authentication failed", appError.Message)
		assert.Equal(t, []model.ErrorDetail{}, appError.Details)
	})
}
