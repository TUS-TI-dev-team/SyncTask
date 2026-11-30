package middleware

import (
	"context"
	"testing"
	"time"

	"synctask/backend/model"

	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type mockLoginSessionService struct {
	validateSessionFunc func(context.Context, string) (*model.LoginSessionServiceResult, error)
}

func (m *mockLoginSessionService) ValidateSession(ctx context.Context, ID string) (*model.LoginSessionServiceResult, error) {
	return m.validateSessionFunc(ctx, ID)
}

func TestAuthHandler(t *testing.T) {
	previousMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(previousMode) })

	t.Run("正常系: セッションの有効性を確認成功、次のハンドラへ移譲", func(t *testing.T) {
		expirationDate := time.Date(2026, 8, 29, 12, 0, 0, 0, time.FixedZone("JST", 9*60*60))
		sessionID := "00000000-0000-0000-0000-000000000000"
		userID := "018f47a2-9c3d-7abc-8def-000000000000"

		svc := &mockLoginSessionService{validateSessionFunc: func(_ context.Context, ID string) (*model.LoginSessionServiceResult, error) {
			assert.Equal(t, sessionID, ID)
			return &model.LoginSessionServiceResult{UserID: userID, ExpiresAt: expirationDate}, nil
		}}

		req := httptest.NewRequest(http.MethodPost, "/tasks", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieKey, Value: sessionID})

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		Auth(svc)(c)

		assert.False(t, c.IsAborted(), "expected not to be aborted")

		actualUserID, ok := GetUserID(c)
		assert.Equal(t, true, ok)
		assert.Equal(t, userID, actualUserID)

		actualExpiresAt, ok := GetExpiresAt(c)
		assert.Equal(t, true, ok)
		assert.Equal(t, expirationDate, actualExpiresAt)
	})

}
