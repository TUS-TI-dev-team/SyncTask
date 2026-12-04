package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"synctask/backend/model"

	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockLoginSessionService struct {
	validateSessionFunc func(context.Context, string) (*model.LoginSessionServiceResult, error)
}

func (m *mockLoginSessionService) ValidateSession(ctx context.Context, ID string) (*model.LoginSessionServiceResult, error) {
	return m.validateSessionFunc(ctx, ID)
}

type myError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *myError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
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

	t.Run("異常系: Cookieが無い場合", func(t *testing.T) {
		svc := &mockLoginSessionService{validateSessionFunc: nil}

		req := httptest.NewRequest(http.MethodPost, "/tasks", nil)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		Auth(svc)(c)

		assert.True(t, c.IsAborted())
		assert.Equal(t, http.StatusUnauthorized, w.Code)

		var response model.AppError
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		assert.Equal(t, 401, response.StatusCode)
		assert.Equal(t, "UNAUTHORIZED", response.Code)
		assert.Equal(t, "authentication failed", response.Message)
		assert.Equal(t, []model.ErrorDetail{}, response.Details)
	})

	t.Run("異常系: セッションIDがUUIDの形式ではない場合", func(t *testing.T) {
		sessionID := "abcde"

		svc := &mockLoginSessionService{validateSessionFunc: nil}

		req := httptest.NewRequest(http.MethodPost, "/tasks", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieKey, Value: sessionID})

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		Auth(svc)(c)

		assert.True(t, c.IsAborted())
		assert.Equal(t, http.StatusUnauthorized, w.Code)

		var response model.AppError
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		assert.Equal(t, 401, response.StatusCode)
		assert.Equal(t, "UNAUTHORIZED", response.Code)
		assert.Equal(t, "authentication failed", response.Message)
		assert.Equal(t, []model.ErrorDetail{}, response.Details)
	})

	t.Run("異常系: ValidateSessionがAppErrorを返した場合", func(t *testing.T) {
		sessionID := "00000000-0000-0000-0000-000000000000"

		svc := &mockLoginSessionService{validateSessionFunc: func(_ context.Context, ID string) (*model.LoginSessionServiceResult, error) {
			return nil, &model.AppError{StatusCode: http.StatusInternalServerError, Code: "INTERNAL_SERVER_ERROR", Message: "internal server error", Details: []model.ErrorDetail{}}
		}}

		req := httptest.NewRequest(http.MethodPost, "/tasks", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieKey, Value: sessionID})

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		Auth(svc)(c)

		assert.True(t, c.IsAborted())
		assert.Equal(t, http.StatusInternalServerError, w.Code)

		var response model.ErrorResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		assert.Equal(t, "INTERNAL_SERVER_ERROR", response.Error.Code)
		assert.Equal(t, "internal server error", response.Error.Message)
		assert.Equal(t, []model.ErrorDetail{}, response.Error.Details)
	})

	t.Run("異常系: ValidateSessionがAppError以外のエラーを返した場合", func(t *testing.T) {
		sessionID := "00000000-0000-0000-0000-000000000000"

		svc := &mockLoginSessionService{validateSessionFunc: func(_ context.Context, ID string) (*model.LoginSessionServiceResult, error) {
			return nil, &myError{StatusCode: 500, Code: "INTERNAL_SERVER_ERROR", Message: "myError: internal server error"}
		}}

		req := httptest.NewRequest(http.MethodPost, "/tasks", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieKey, Value: sessionID})

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		Auth(svc)(c)

		assert.True(t, c.IsAborted())
		assert.Equal(t, http.StatusInternalServerError, w.Code)

		var response model.ErrorResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		assert.Equal(t, "INTERNAL_SERVER_ERROR", response.Error.Code)
		assert.Equal(t, "サーバー内部でエラーが発生しました。", response.Error.Message)
		assert.Equal(t, []model.ErrorDetail{}, response.Error.Details)
	})
}
