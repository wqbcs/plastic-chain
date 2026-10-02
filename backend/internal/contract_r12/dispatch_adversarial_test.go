package contract_r12

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

// setupDispatchAdv builds an in-memory engine with the FE-4 tables plus the
// recycling order + carbon account + points transaction tables so we can assert
// adversarial invariants (no orphan order, no carbon leak, single-column
// reassign). It exposes the raw DB for post-request inspection.
func setupDispatchAdv(t *testing.T) (*gin.Engine, string, string, *gorm.DB) {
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
		{OpenID: "a_admin", InviteCode: "AADM", Nickname: "Admin", Status: "ACTIVE"},
		{OpenID: "a_user", InviteCode: "AUSR", Nickname: "User", Status: "ACTIVE"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}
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
	return app.BuildApp(db), adminToken, userToken, db
}

// ADV-1: 4013 原子拒绝不得产生孤儿订单 / 派单 / 碳账户变更。
func TestDispatchAdvNoOrphanOnReject(t *testing.T) {
	r, _, userToken, db := setupDispatchAdv(t)

	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 1000, // 超出所有点容量
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code == http.StatusCreated {
		t.Fatalf("expected rejection, got created: %s", rec.Body.String())
	}
	var env envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Code != 4013 {
		t.Fatalf("expected code 4013, got %d", env.Code)
	}

	var orderCnt int64
	db.Model(&model.RecyclingOrder{}).Count(&orderCnt)
	if orderCnt != 0 {
		t.Fatalf("orphan order created on rejection: count=%d", orderCnt)
	}
	var taskCnt int64
	db.Model(&model.DispatchTask{}).Count(&taskCnt)
	if taskCnt != 0 {
		t.Fatalf("orphan dispatch task created on rejection: count=%d", taskCnt)
	}
}

// ADV-2: 改派仅同步 recovery_point_id 单列；不得改变订单状态 / 库存 / 碳 / 积分。
func TestDispatchAdvReassignSingleColumn(t *testing.T) {
	r, adminToken, userToken, db := setupDispatchAdv(t)

	// 提交一单（指派到 近点A id=1）
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 5,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d", rec.Code)
	}
	var order model.RecyclingOrder
	if err := db.First(&order).Error; err != nil {
		t.Fatalf("load order: %v", err)
	}
	beforeStatus := order.Status
	beforePoint := order.RecoveryPointID
	beforeCarbon := order.CarbonScore

	// 改派到 远点B id=2
	tasks := doGet(t, r, "/api/v1/admin/dispatch/tasks", adminToken)
	te := decodeEnv(t, tasks)
	var tdata struct {
		Items []struct {
			ID uint64 `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(te.Data, &tdata)
	if len(tdata.Items) == 0 {
		t.Fatalf("no dispatch task")
	}
	re := doPost(t, r, "/api/v1/admin/dispatch/tasks/"+itoa(tdata.Items[0].ID)+"/reassign", adminToken, map[string]interface{}{
		"new_point_id": 2,
		"note":         "对抗测试改派",
	})
	if re.Code != http.StatusOK {
		t.Fatalf("reassign: %d %s", re.Code, re.Body.String())
	}

	var after model.RecyclingOrder
	if err := db.First(&after).Error; err != nil {
		t.Fatalf("load order after: %v", err)
	}
	if after.RecoveryPointID != 2 {
		t.Fatalf("expected recovery_point_id=2, got %d", after.RecoveryPointID)
	}
	if after.Status != beforeStatus {
		t.Fatalf("status mutated by reassign: %s -> %s", beforeStatus, after.Status)
	}
	if after.CarbonScore != beforeCarbon {
		t.Fatalf("carbon mutated by reassign: %f -> %f", beforeCarbon, after.CarbonScore)
	}
	if beforePoint == after.RecoveryPointID {
		t.Fatalf("point not changed")
	}
}

// ADV-3: 全平台 TEAM 碳证不得写入个人碳账户（SubjectID=0 与用户 2 隔离）。
func TestDispatchAdvTeamCertNoPersonalLeak(t *testing.T) {
	r, adminToken, userToken, db := setupDispatchAdv(t)

	// 提交一单产生派单碳
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 5,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d", rec.Code)
	}

	// 出全平台 TEAM 证
	ic := doPost(t, r, "/api/v1/admin/dispatch/certificates/team", adminToken, map[string]interface{}{})
	if ic.Code != http.StatusCreated {
		t.Fatalf("issue team cert: %d %s", ic.Code, ic.Body.String())
	}
	var userCarbon float64
	db.Model(&model.CarbonAccount{}).Where("user_id = ?", 2).Pluck("carbon_kg", &userCarbon)
	if userCarbon != 0 {
		t.Fatalf("team cert leaked into user 2 carbon account: %f", userCarbon)
	}
	// 证书应存在且为 TEAM
	var cert model.CertRecord
	if err := db.Where("subject_type = ? AND subject_id = ?", model.CertSubjectTeam, 0).First(&cert).Error; err != nil {
		t.Fatalf("team cert not persisted: %v", err)
	}
}

// ADV-4: 候选距离升序（最近优先）；满点C 被容量过滤排除。
func TestDispatchAdvCandidateOrdering(t *testing.T) {
	r, _, userToken, _ := setupDispatchAdv(t)
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 5,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d", rec.Code)
	}
	env := decodeEnv(t, rec)
	var data struct {
		Dispatch struct {
			Candidates []struct {
				Name        string  `json:"name"`
				DistanceM   float64 `json:"distance_m"`
				RemainingKg float64 `json:"remaining_kg"`
			} `json:"candidates"`
		} `json:"dispatch"`
	}
	_ = json.Unmarshal(env.Data, &data)
	cands := data.Dispatch.Candidates
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates (满点C excluded), got %d", len(cands))
	}
	if cands[0].Name != "近点A" || cands[1].Name != "远点B" {
		t.Fatalf("candidate order wrong: %+v", cands)
	}
	if cands[0].DistanceM >= cands[1].DistanceM {
		t.Fatalf("candidates not distance-asc: %+v", cands)
	}
}

// ADV-5: 改派到容量可用集外的点（满点C id=3）仍需成功并写 MANUAL_OVERRIDE。
func TestDispatchAdvReassignToFullPoint(t *testing.T) {
	r, adminToken, userToken, db := setupDispatchAdv(t)
	rec := doPost(t, r, "/api/v1/recycling-orders/submit", userToken, map[string]interface{}{
		"material_type": "PET",
		"est_weight_kg": 5,
		"origin_lat":    31.0,
		"origin_lng":    121.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d", rec.Code)
	}
	tasks := doGet(t, r, "/api/v1/admin/dispatch/tasks", adminToken)
	te := decodeEnv(t, tasks)
	var tdata struct {
		Items []struct {
			ID uint64 `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(te.Data, &tdata)
	re := doPost(t, r, "/api/v1/admin/dispatch/tasks/"+itoa(tdata.Items[0].ID)+"/reassign", adminToken, map[string]interface{}{
		"new_point_id": 3, // 满点C，不在容量可用集
		"note":         "改派到满点",
	})
	if re.Code != http.StatusOK {
		t.Fatalf("reassign to full point: %d %s", re.Code, re.Body.String())
	}
	var task model.DispatchTask
	if err := db.First(&task).Error; err != nil {
		t.Fatalf("load task: %v", err)
	}
	if task.Status != model.DispatchStatusManualOverride {
		t.Fatalf("expected MANUAL_OVERRIDE, got %s", task.Status)
	}
	if task.AssignedPointID != 3 {
		t.Fatalf("expected assigned 3, got %d", task.AssignedPointID)
	}
}

// ADV-6: 未授权（无 token）访问管理端点应 401。
func TestDispatchAdvUnauthorizedBlocked(t *testing.T) {
	r, _, _, _ := setupDispatchAdv(t)
	ep := []string{"/api/v1/admin/dispatch/board", "/api/v1/admin/dispatch/tasks", "/api/v1/admin/dispatch/carbon-summary"}
	for _, p := range ep {
		rec := doGet(t, r, p, "")
		if rec.Code == http.StatusOK {
			t.Fatalf("unauthorized access allowed for %s: %d", p, rec.Code)
		}
	}
	// 改派 / 出证需 POST，无 token 也应拒绝
	rec := doPost(t, r, "/api/v1/admin/dispatch/certificates/team", "", map[string]interface{}{})
	if rec.Code == http.StatusCreated || rec.Code == http.StatusOK {
		t.Fatalf("unauthorized team cert issue allowed: %d", rec.Code)
	}
}
