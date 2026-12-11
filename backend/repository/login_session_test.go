package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoginSessionRepository_FindBySessionID(t *testing.T) {
	t.Run("正常系: 一致するユーザーを発見して、ユーザーIDと有効期限を返す", func(t *testing.T) {
		sessionID := "00000000-0000-0000-0000-000000000000"
		userID := "018f47a2-9c3d-7abc-8def-000000000000"
		expirationDate := time.Date(2026, 8, 29, 12, 0, 0, 0, time.FixedZone("JST", 9*60*60))

		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		repo := NewLoginSessionRepository(db)

		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT SESSION_ID, USER_ID, EXPIRES_AT FROM LOGIN_SESSION WHERE SESSION_ID = \$1 FOR UPDATE`).
			WithArgs(sessionID).
			WillReturnRows(sessionRows().AddRow(sessionID, userID, expirationDate))
		mock.ExpectCommit()

		result, err := repo.FindBySessionID(context.Background(), sessionID)

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, userID, result.UserID)
		assert.Equal(t, expirationDate, result.ExpiresAt)
	})

	t.Run("異常系:selectLoginSessionが予期せぬエラーを返した場合", func(t *testing.T) {
		// TODO: implement here
	})

	t.Run("異常系:該当するセッションが見つからなかった場合", func(t *testing.T) {
		// TODO: implement here
	})
}

func sessionRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"SESSION_ID", "USER_ID", "EXPIRES_AT"})
}
