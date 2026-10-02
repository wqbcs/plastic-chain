package contract_r12

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

// setupDispatch builds the engine against a fresh in-memory sqlite DB with the
// FE-4 dispatch tables migrated and seeded: an admin, a C-end user, three
// ACTIVE recovery points with differing capacity/load, and a transport carbon
// coefficient. It returns the engine, admin token and C-end token.
func setupDispatch(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	os.Setenv("JWT_SECRET", "test-secret")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.RecoveryPoint{},
		&model.RecyclingOrder{},
		&model.DispatchTask{},
		&model.CarbonCoefficient{},
		&model.CertRecord{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := []model.User{
		{OpenID: "d_admin", InviteCode: "DADM", Nickname: "Admin", Status: "ACTIVE"},
		{OpenID: "d_user", InviteCode: "DUSR", Nickname: "User", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}

	// 三个 ACTIVE 回收点，围绕原点 (31.0, 121.0)。
	points := []model.RecoveryPoint{
		{Name: "近点A", Address: "a", Lat: 31.001, Lng: 121.001, ManagerUserID: 1, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100},
		{Name: "远点B", Address: "b", Lat: 31.005, Lng: 121.005, ManagerUserID: 1, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100},
		{Name: "满点C", Address: "c", Lat: 31.002, Lng: 121.002, ManagerUserID: 1, Status: "ACTIVE", CurrentStockKg: 99, CapacityPerDayKg: 100},
	}
	for i := range points {
		if err := db.Create(&points[i]).Error; err != nil {
			t.Fatalf("seed point: %v", err)
		}
	}
	// 运输碳因子
	if err := db.Create(&model.CarbonCoefficient{
		MaterialType: "PET", TransportEmissionFactor: 0.1, RecycleReductionFactor: 3.0, IsActive: true,
	}).Error; err != nil {
		t.Fatalf("seed coeff: %v", err)
	}

	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	adminToken, err := jwt.GenerateAccessToken(1, "admin")
	if err != nil {
		t.Fatalf("admin token: %v", err)
	}
	userToken, err := jwt.GenerateAccessToken(2, "user")
	if err != nil {
		t.Fatalf("user token: %v", err)
	}
	return app.BuildApp(db), adminToken, userToken
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"message"`
	Data json.RawMessage `json:"data"`
}

func decodeEnv(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	var e envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("decode envelope: %v body=%s", err, rec.Body.String())
	}
	return e
}

func TestDispatchSubmitRecommendsAndAssigns(t *testing.T) {
	r, adminToken, userToken := setupDispatch(t)

	// 提交带定位：重量 5kg，PET。满点C 容量不足被排除；候选应为 近点A、远点B。
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 5,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit status=%d body=%s", rec.Code, rec.Body.String())
	}
	env := decodeEnv(t, rec)
	var data struct {
		OrderID  uint64 `json:"order_id"`
		Dispatch struct {
			AssignedPointID uint64  `json:"assigned_point_id"`
			DistanceM       float64 `json:"distance_m"`
			SavedCarbonKg   float64 `json:"saved_carbon_kg"`
			Candidates      []struct {
				PointID     uint64  `json:"point_id"`
				Name        string  `json:"name"`
				DistanceM   float64 `json:"distance_m"`
				RemainingKg float64 `json:"remaining_kg"`
			} `json:"candidates"`
		} `json:"dispatch"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if len(data.Dispatch.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(data.Dispatch.Candidates))
	}
	if data.Dispatch.Candidates[0].Name != "近点A" {
		t.Fatalf("expected nearest candidate 近点A, got %s", data.Dispatch.Candidates[0].Name)
	}
	if data.Dispatch.SavedCarbonKg <= 0 {
		t.Fatalf("expected positive saved carbon, got %f", data.Dispatch.SavedCarbonKg)
	}
	_ = adminToken
}

func TestDispatchNoAvailablePointRejected(t *testing.T) {
	r, _, userToken := setupDispatch(t)
	// 原点附近所有点容量均不足（提交 1000kg）=> 原子拒绝，不建订单。
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 1000,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code == http.StatusCreated {
		t.Fatalf("expected rejection, got created: %s", rec.Body.String())
	}
	env := decodeEnv(t, rec)
	// 业务码 4013（NoAvailableRecoveryPoint）
	if env.Code != 4013 {
		t.Fatalf("expected code 4013, got %d msg=%s", env.Code, env.Msg)
	}
}

func TestDispatchBoardTasksReassignSummaryCert(t *testing.T) {
	r, adminToken, userToken := setupDispatch(t)

	// 先提交一单，产生派单
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 5,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d", rec.Code)
	}

	// 看板：3 个 ACTIVE 点
	board := doGet(t, r, "/api/v1/admin/dispatch/board", adminToken)
	if board.Code != http.StatusOK {
		t.Fatalf("board: %d %s", board.Code, board.Body.String())
	}
	be := decodeEnv(t, board)
	var bdata struct {
		Boards []struct {
			PointID       uint64  `json:"point_id"`
			Name          string  `json:"name"`
			LoadPct       float64 `json:"load_pct"`
			TodayAssigned int64   `json:"today_assigned"`
			PendingVerify int64   `json:"pending_verify"`
		} `json:"boards"`
	}
	if err := json.Unmarshal(be.Data, &bdata); err != nil {
		t.Fatalf("decode board: %v", err)
	}
	if len(bdata.Boards) != 3 {
		t.Fatalf("expected 3 board rows, got %d", len(bdata.Boards))
	}

	// 列表
	tasks := doGet(t, r, "/api/v1/admin/dispatch/tasks", adminToken)
	if tasks.Code != http.StatusOK {
		t.Fatalf("tasks: %d", tasks.Code)
	}
	te := decodeEnv(t, tasks)
	var tdata struct {
		Items []struct {
			ID              uint64 `json:"id"`
			AssignedPointID uint64 `json:"assigned_point_id"`
			Status          string `json:"status"`
		} `json:"items"`
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(te.Data, &tdata); err != nil {
		t.Fatalf("decode tasks: %v", err)
	}
	if tdata.Pagination.Total < 1 || len(tdata.Items) < 1 {
		t.Fatalf("expected >=1 task")
	}
	taskID := tdata.Items[0].ID

	// 改派到「满点C」(id=3)：仅同步 recovery_point_id + 写 MANUAL_OVERRIDE
	re := doPost(t, r, "/api/v1/admin/dispatch/tasks/"+itoa(taskID)+"/reassign", adminToken, map[string]interface{}{
		"new_point_id": 3,
		"note":         "手动改派测试",
	})
	if re.Code != http.StatusOK {
		t.Fatalf("reassign: %d %s", re.Code, re.Body.String())
	}
	ree := decodeEnv(t, re)
	var redata struct {
		Task struct {
			ID              uint64 `json:"id"`
			Status          string `json:"status"`
			AssignedPointID uint64 `json:"assigned_point_id"`
			OperatorID      uint64 `json:"operator_id"`
			Note            string `json:"note"`
		} `json:"task"`
	}
	if err := json.Unmarshal(ree.Data, &redata); err != nil {
		t.Fatalf("decode reassign: %v", err)
	}
	if redata.Task.Status != model.DispatchStatusManualOverride {
		t.Fatalf("expected MANUAL_OVERRIDE, got %s", redata.Task.Status)
	}
	if redata.Task.AssignedPointID != 3 {
		t.Fatalf("expected assigned point 3, got %d", redata.Task.AssignedPointID)
	}

	// 碳汇总
	cs := doGet(t, r, "/api/v1/admin/dispatch/carbon-summary", adminToken)
	if cs.Code != http.StatusOK {
		t.Fatalf("carbon-summary: %d", cs.Code)
	}
	cse := decodeEnv(t, cs)
	var csdata struct {
		SavedCarbonKg float64 `json:"saved_carbon_kg"`
	}
	if err := json.Unmarshal(cse.Data, &csdata); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if csdata.SavedCarbonKg <= 0 {
		t.Fatalf("expected positive carbon summary, got %f", csdata.SavedCarbonKg)
	}

	// 全平台 TEAM 证书
	ic := doPost(t, r, "/api/v1/admin/dispatch/certificates/team", adminToken, map[string]interface{}{})
	if ic.Code != http.StatusCreated {
		t.Fatalf("issue team cert: %d %s", ic.Code, ic.Body.String())
	}
	ice := decodeEnv(t, ic)
	var icdata struct {
		SubjectType string  `json:"subject_type"`
		SubjectID   uint64  `json:"subject_id"`
		CarbonKg    float64 `json:"carbon_kg"`
		CertNo      string  `json:"cert_no"`
	}
	if err := json.Unmarshal(ice.Data, &icdata); err != nil {
		t.Fatalf("decode cert: %v", err)
	}
	if icdata.SubjectType != model.CertSubjectTeam {
		t.Fatalf("expected TEAM cert, got %s", icdata.SubjectType)
	}
	if icdata.SubjectID != 0 {
		t.Fatalf("expected subject_id 0, got %d", icdata.SubjectID)
	}
	if icdata.CarbonKg <= 0 || icdata.CertNo == "" {
		t.Fatalf("unexpected team cert payload: %+v", icdata)
	}
}

func itoa(u uint64) string {
	if u == 0 {
		return "0"
	}
	var b []byte
	for u > 0 {
		b = append([]byte{byte('0' + u%10)}, b...)
		u /= 10
	}
	return string(b)
}
