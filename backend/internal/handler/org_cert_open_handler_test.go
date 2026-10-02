package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/plastic-chain/backend/internal/service"
)

type mockOrgCertService struct {
	VerifyOrgCertFn       func(orgID uint64) (*service.OrgCertVerifyResp, error)
	VerifyOrgChainFn      func() (*service.ProducerChainVerifyResult, error)
	ProducerCheckpointFn  func() (*service.ProducerCheckpointResult, error)
}

func (m *mockOrgCertService) UpdateCert(orgID, operatorID uint64, fields service.OrgCertUpdateFields) error {
	return nil
}

func (m *mockOrgCertService) GetProducerCert(orgID uint64) (*service.ProducerView, error) {
	return &service.ProducerView{}, nil
}

func (m *mockOrgCertService) VerifyOrgCert(orgID uint64) (*service.OrgCertVerifyResp, error) {
	if m.VerifyOrgCertFn != nil {
		return m.VerifyOrgCertFn(orgID)
	}
	return &service.OrgCertVerifyResp{}, nil
}

func (m *mockOrgCertService) VerifyOrgChain() (*service.ProducerChainVerifyResult, error) {
	if m.VerifyOrgChainFn != nil {
		return m.VerifyOrgChainFn()
	}
	return &service.ProducerChainVerifyResult{}, nil
}

func (m *mockOrgCertService) ProducerCheckpoint() (*service.ProducerCheckpointResult, error) {
	if m.ProducerCheckpointFn != nil {
		return m.ProducerCheckpointFn()
	}
	return &service.ProducerCheckpointResult{}, nil
}

func TestOrgCertOpenHandler_Verify(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewOrgCertOpenHandler(&mockOrgCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/123/verify", nil)
	c.Params = []gin.Param{{Key: "org_id", Value: "123"}}

	svc.Verify(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestOrgCertOpenHandler_Verify_BadOrgID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewOrgCertOpenHandler(&mockOrgCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/abc/verify", nil)
	c.Params = []gin.Param{{Key: "org_id", Value: "abc"}}

	svc.Verify(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgCertOpenHandler_Verify_ZeroOrgID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewOrgCertOpenHandler(&mockOrgCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/0/verify", nil)
	c.Params = []gin.Param{{Key: "org_id", Value: "0"}}

	svc.Verify(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgCertOpenHandler_VerifyChain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewOrgCertOpenHandler(&mockOrgCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/chain", nil)

	svc.VerifyChain(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestOrgCertOpenHandler_VerifyChain_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockOrgCertService{
		VerifyOrgChainFn: func() (*service.ProducerChainVerifyResult, error) {
			return nil, fmt.Errorf("chain error")
		},
	}
	svc := NewOrgCertOpenHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/chain", nil)

	svc.VerifyChain(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestOrgCertOpenHandler_Checkpoint_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockOrgCertService{
		ProducerCheckpointFn: func() (*service.ProducerCheckpointResult, error) {
			return nil, fmt.Errorf("checkpoint error")
		},
	}
	svc := NewOrgCertOpenHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/checkpoint", nil)

	svc.Checkpoint(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestOrgCertOpenHandler_Verify_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockOrgCertService{
		VerifyOrgCertFn: func(orgID uint64) (*service.OrgCertVerifyResp, error) {
			return nil, fmt.Errorf("verify error")
		},
	}
	svc := NewOrgCertOpenHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/org-certs/123/verify", nil)
	c.Params = []gin.Param{{Key: "org_id", Value: "123"}}

	svc.Verify(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
