package handler

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/assert"
)

// runMapServiceError feeds one service error through the shared mapper and returns
// the recorded HTTP status plus decoded envelope.
func runMapServiceError(t *testing.T, err error) (int, map[string]any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	mapServiceError(c, err)

	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("mapServiceError wrote non-JSON body: %v", err)
	}
	return w.Code, body
}

func TestMapServiceError_NotFoundSentinels(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
	}{
		{"batch not found", errcode.ErrBatchNotFound, errcode.BatchNotFound},
		{"cert not found", errcode.ErrCertNotFound, errcode.CertNotFound},
		{"generic not found", errcode.ErrNotFound, errcode.NotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := runMapServiceError(t, tc.err)
			assert.Equal(t, 404, status)
			assert.EqualValues(t, tc.code, body["code"])
			assert.Nil(t, body["data"])
		})
	}
}

func TestMapServiceError_BadRequestSentinels(t *testing.T) {
	t.Run("invalid transition", func(t *testing.T) {
		status, body := runMapServiceError(t, errcode.ErrBatchInvalidTransition)
		assert.Equal(t, 400, status)
		assert.EqualValues(t, errcode.BatchInvalidTransition, body["code"])
	})
	t.Run("invalid param", func(t *testing.T) {
		status, body := runMapServiceError(t, errcode.ErrInvalidParam)
		assert.Equal(t, 400, status)
		assert.EqualValues(t, errcode.BadRequestParam, body["code"])
	})
}

func TestMapServiceError_ForbiddenSentinels(t *testing.T) {
	t.Run("shop not bound", func(t *testing.T) {
		status, body := runMapServiceError(t, errcode.ErrShopNotBound)
		assert.Equal(t, 403, status)
		assert.EqualValues(t, errcode.ShopNotBound, body["code"])
	})
	t.Run("forbidden access", func(t *testing.T) {
		status, body := runMapServiceError(t, errcode.ErrForbiddenAccess)
		assert.Equal(t, 403, status)
		assert.EqualValues(t, errcode.ForbiddenAccess, body["code"])
	})
}

func TestMapServiceError_DefaultInternalError(t *testing.T) {
	status, body := runMapServiceError(t, errors.New("boom: database unreachable"))
	assert.Equal(t, 500, status)
	assert.EqualValues(t, errcode.DatabaseError, body["code"])
	assert.Equal(t, "internal error", body["message"])
	assert.Nil(t, body["data"])
}
