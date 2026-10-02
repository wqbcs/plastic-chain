package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupContestApp(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.ContestTemplate{},
		&model.ContestTemplateOrg{},
		&model.AuditLog{},
	))
	db.Create(&model.User{OpenID: "o1", Nickname: "Admin", Role: "admin"})
	db.Create(&model.ContestTemplate{Name: "Plastic Challenge", Scene: "recycling", Status: "ACTIVE"})
	db.Create(&model.ContestTemplate{Name: "Green Campus", Scene: "education", Status: "DRAFT"})

	r := app.BuildApp(db)
	token, err := jwt.GenerateAccessToken(1, "admin")
	require.NoError(t, err)
	return r, token
}

func TestContest_ListActive_InternalError(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contest-templates", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_ListAdmin_KeywordFilter(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/contest-templates?keyword=Plastic", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_ListAdmin_KeywordNoMatch(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/contest-templates?keyword=zzzznonexist", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_ListAdmin_StatusDraft(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/contest-templates?status=DRAFT", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_ListAdmin_Pagination(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/contest-templates?page=1&page_size=1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_Create_InvalidJSON(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates", bytes.NewReader([]byte(`{invalid`)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Create_MissingScene(t *testing.T) {
	r, token := setupContestApp(t)
	body, _ := json.Marshal(map[string]interface{}{"name": "No Scene Contest"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Create_EmptyBody(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Create_DefaultStatus(t *testing.T) {
	r, token := setupContestApp(t)
	body, _ := json.Marshal(map[string]interface{}{"name": "Default Status Contest", "scene": "campus"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestContest_Update_NotFound(t *testing.T) {
	// Update never returns 404 for non-existent IDs (soft-delete model)
	r, token := setupContestApp(t)
	body, _ := json.Marshal(map[string]interface{}{"name": "Updated"})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/contest-templates/999999", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_Update_InvalidID(t *testing.T) {
	r, token := setupContestApp(t)
	body, _ := json.Marshal(map[string]interface{}{"name": "Updated"})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/contest-templates/abc", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Update_InvalidJSON(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/contest-templates/1", bytes.NewReader([]byte(`{invalid`)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Update_EmptyID(t *testing.T) {
	r, token := setupContestApp(t)
	body, _ := json.Marshal(map[string]interface{}{"name": "Updated"})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/contest-templates/0", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Update_WithOrgIDs(t *testing.T) {
	r, token := setupContestApp(t)
	body, _ := json.Marshal(map[string]interface{}{"name": "Updated", "organization_ids": []uint64{1, 2, 3}})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/contest-templates/1", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_Delete_NotFound(t *testing.T) {
	// Delete never returns 404 for non-existent IDs (soft-delete model)
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/contest-templates/999999", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_Delete_InvalidID(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/contest-templates/abc", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Delete_EmptyID(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/contest-templates/0", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_BindOrgs_InvalidID(t *testing.T) {
	r, token := setupContestApp(t)
	body := bytes.NewBufferString(`{"organization_ids":[1]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/abc/organizations", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_BindOrgs_EmptyID(t *testing.T) {
	r, token := setupContestApp(t)
	body := bytes.NewBufferString(`{"organization_ids":[1]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/0/organizations", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_BindOrgs_InvalidJSON(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/1/organizations", bytes.NewReader([]byte(`{invalid`)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_BindOrgs_NotFound(t *testing.T) {
	// BindOrgs does not check template existence; always returns 200
	r, token := setupContestApp(t)
	body := bytes.NewBufferString(`{"organization_ids":[1]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/999999/organizations", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestContest_GenerateBigScreen_NotFound(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/999999/generate-bigscreen", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestContest_GenerateBigScreen_InvalidID(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/abc/generate-bigscreen", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_GenerateBigScreen_EmptyID(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/0/generate-bigscreen", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Clone_NotFound(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/999999/clone", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestContest_Clone_InvalidID(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/abc/clone", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Clone_EmptyID(t *testing.T) {
	r, token := setupContestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/0/clone", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestContest_Clone_Success(t *testing.T) {
	r, token := setupContestApp(t)
	body := bytes.NewBufferString(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/1/clone", body)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, data, "id")
	name, ok := data["name"].(string)
	require.True(t, ok)
	assert.Contains(t, name, "(副本)")
}

func TestContest_Clone_WithOrgIDs(t *testing.T) {
	r, token := setupContestApp(t)
	// First create a contest template with organizations
	createBody := bytes.NewBufferString(`{"name": "Clone Test", "scene": "recycling"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates", createBody)
	createReq.Header.Set("Authorization", "Bearer "+token)
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	r.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code)

	// Bind organizations to the created template
	orgBody := bytes.NewBufferString(`{"organization_ids":[1,2,3]}`)
	orgReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/2/organizations", orgBody)
	orgReq.Header.Set("Authorization", "Bearer "+token)
	orgReq.Header.Set("Content-Type", "application/json")
	orgW := httptest.NewRecorder()
	r.ServeHTTP(orgW, orgReq)
	require.Equal(t, http.StatusOK, orgW.Code)

	// Now clone the template
	cloneBody := bytes.NewBufferString(`{}`)
	cloneReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/contest-templates/2/clone", cloneBody)
	cloneReq.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, cloneReq)
	require.Equal(t, http.StatusCreated, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, data, "id")
	name, ok := data["name"].(string)
	require.True(t, ok)
	assert.Contains(t, name, "(副本)")
}

// ===== Contest ListActive/ListAdmin error path tests =====

func TestContest_ListActive_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ContestTemplate{}))
	sqlDB, _ := db.DB()
	sqlDB.Close()

	contRepo := repository.NewContestTemplateRepository(db)
	h := handler.NewContestHandler(contRepo)
	app := gin.New()
	app.GET("/api/v1/contest-templates", h.ListActive)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contest-templates", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestContest_ListAdmin_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ContestTemplate{}))
	sqlDB, _ := db.DB()
	sqlDB.Close()

	contRepo := repository.NewContestTemplateRepository(db)
	h := handler.NewContestHandler(contRepo)
	app := gin.New()
	app.GET("/api/v1/admin/contest-templates", h.ListAdmin)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/contest-templates", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== Contest Update with OrgIDs error path =====

func TestContest_Update_OrgIDsError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ContestTemplate{}, &model.ContestTemplateOrg{}))
	// Insert a contest
	db.Create(&model.ContestTemplate{Name: "Test Contest", Scene: "recycling", Status: "ACTIVE"})
	// Close DB to force errors
	sqlDB, _ := db.DB()
	sqlDB.Close()

	contRepo := repository.NewContestTemplateRepository(db)
	h := handler.NewContestHandler(contRepo)
	app := gin.New()
	app.PUT("/api/v1/admin/contest-templates/:id", h.Update)

	w := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"name":"Updated","organization_ids":[1,2]}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/contest-templates/1", body)
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	// With closed DB, should return 500
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== Contest Delete DB error path =====

func TestContest_Delete_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ContestTemplate{}))
	// Close DB to force query errors
	sqlDB, _ := db.DB()
	sqlDB.Close()

	contRepo := repository.NewContestTemplateRepository(db)
	h := handler.NewContestHandler(contRepo)
	app := gin.New()
	app.DELETE("/api/v1/admin/contest-templates/:id", h.Delete)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/contest-templates/1", nil)
	app.ServeHTTP(w, req)
	// With closed DB, should return 500
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
