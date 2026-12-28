package handler_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
)

// 这一组用例守的是闭环里唯一的破点：没有核验员账号，M 端（/m/login）在真实数据下
// 100% 登不进来，于是订单永远不会 VERIFIED，积分与碳账永远不落账。
// 所以这里断言的不只是 HTTP 码，还有「库被写成了什么」。

type fakePointRepo struct {
	point    *model.RecoveryPoint
	holder   *model.RecoveryPoint // FindByContactPhone 的返回（一号多点场景）
	findErr  error
	holderOK bool
	updated  map[string]interface{}
	updCalls int
}

func (f *fakePointRepo) FindByID(id uint64) (*model.RecoveryPoint, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if f.point == nil || f.point.ID != id {
		return nil, errcode.ErrNotFound
	}
	return f.point, nil
}

func (f *fakePointRepo) FindByContactPhone(phone string) (*model.RecoveryPoint, error) {
	if f.holderOK && f.holder != nil {
		return f.holder, nil
	}
	return nil, errcode.ErrNotFound
}

func (f *fakePointRepo) UpdateFields(id uint64, changes map[string]interface{}) error {
	f.updCalls++
	f.updated = changes
	return nil
}

type fakeUserRepo struct {
	existing   *model.User
	findErr    error
	created    *model.User
	updates    []map[string]interface{}
	updateErr  error
	createErr  error
	updateCall int
}

func (f *fakeUserRepo) FindByPhone(phone string) (*model.User, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if f.existing != nil {
		return f.existing, nil
	}
	return nil, errcode.ErrNotFound
}

func (f *fakeUserRepo) Create(user *model.User) error {
	if f.createErr != nil {
		return f.createErr
	}
	user.ID = 42
	f.created = user
	return nil
}

func (f *fakeUserRepo) Update(id uint64, changes map[string]interface{}) error {
	f.updateCall++
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updates = append(f.updates, changes)
	return nil
}

type bindResp struct {
	Code int `json:"code"`
	Data struct {
		ManagerUserID   uint64 `json:"manager_user_id"`
		Phone           string `json:"phone"`
		Role            string `json:"role"`
		Created         bool   `json:"created"`
		InitialPassword string `json:"initial_password"`
	} `json:"data"`
}

func bindVerifier(t *testing.T, points *fakePointRepo, users *fakeUserRepo, pointID string, body string) (int, bindResp) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := handler.NewVerifierAdminHandler(points, users)
	r.POST("/api/v1/admin/recovery-points/:id/verifier", h.BindVerifier)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/recovery-points/"+pointID+"/verifier", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var parsed bindResp
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w.Code, parsed
}

func activePoint(id uint64, name string) *model.RecoveryPoint {
	return &model.RecoveryPoint{ID: id, Name: name, Status: "ACTIVE"}
}

func TestBindVerifierCreatesManagerWhenPhoneUnknown(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{}

	code, body := bindVerifier(t, points, users, "1", `{"phone":"139 0000 0001"}`)
	require.Equal(t, http.StatusOK, code)
	require.True(t, body.Data.Created)
	require.Equal(t, "manager", body.Data.Role)
	require.Equal(t, "13900000001", body.Data.Phone, "空格必须被规整掉，否则 /m/login 按原样查不到")
	require.Equal(t, uint64(42), body.Data.ManagerUserID)

	require.NotNil(t, users.created, "手机号不存在时必须建账号")
	require.Equal(t, "manager", users.created.Role)
	require.Equal(t, "mgr:13900000001", users.created.OpenID, "M 端账号要和微信访客 openid 分域")
	require.Len(t, body.Data.InitialPassword, 12)
	require.True(t, crypto.ComparePasswordHash(body.Data.InitialPassword, users.created.PasswordHash),
		"返回的初始口令必须能通过库里那份 bcrypt 校验，否则核验员永远登不进")

	// 绑定点位的两个字段必须一起写：只写一半会出现「能登录但点位上没核验员」的悬空态
	require.Equal(t, 1, points.updCalls)
	require.Equal(t, "13900000001", points.updated["contact_phone"])
	require.Equal(t, uint64(42), points.updated["manager_user_id"])
}

func TestBindVerifierReusesAccountWithoutRotatingPassword(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{existing: &model.User{ID: 7, Phone: "13900000002", Role: "manager", PasswordHash: "keep-me"}}

	code, body := bindVerifier(t, points, users, "1", `{"phone":"13900000002"}`)
	require.Equal(t, http.StatusOK, code)
	require.False(t, body.Data.Created)
	require.Empty(t, body.Data.InitialPassword, "没勾重置就不能再发口令")
	require.Equal(t, uint64(7), body.Data.ManagerUserID)
	require.Zero(t, users.updateCall, "口令与角色都无需变，不应产生任何用户更新")
}

func TestBindVerifierResetsPasswordOnlyWhenAsked(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{existing: &model.User{ID: 7, Phone: "13900000003", Role: "manager", PasswordHash: "old"}}

	code, body := bindVerifier(t, points, users, "1", `{"phone":"13900000003","reset_password":true}`)
	require.Equal(t, http.StatusOK, code)
	require.NotEmpty(t, body.Data.InitialPassword)
	require.Len(t, users.updates, 1)
	hash, ok := users.updates[0]["password_hash"].(string)
	require.True(t, ok, "重置时必须写 password_hash")
	require.True(t, crypto.ComparePasswordHash(body.Data.InitialPassword, hash))
}

func TestBindVerifierPromotesOrdinaryUser(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{existing: &model.User{ID: 9, Phone: "13900000004", Role: ""}}

	code, body := bindVerifier(t, points, users, "1", `{"phone":"13900000004"}`)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "manager", body.Data.Role)
	require.Len(t, users.updates, 1)
	require.Equal(t, "manager", users.updates[0]["role"], "普通用户要升级成 manager，否则 MAdminAuth 会拒")
}

func TestBindVerifierRejectsAdminAccount(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{existing: &model.User{ID: 1, Phone: "13900000005", Role: "admin"}}

	code, _ := bindVerifier(t, points, users, "1", `{"phone":"13900000005"}`)
	require.Equal(t, http.StatusConflict, code, "不能把平台管理员改造成点位核验员")
	require.Zero(t, points.updCalls, "被拒绝时不能动点位")
}

func TestBindVerifierRejectsPhoneBoundToAnotherPoint(t *testing.T) {
	points := &fakePointRepo{
		point:    activePoint(2, "西门回收点"),
		holder:   activePoint(1, "东门回收点"),
		holderOK: true,
	}
	users := &fakeUserRepo{}

	code, _ := bindVerifier(t, points, users, "2", `{"phone":"13900000006"}`)
	require.Equal(t, http.StatusConflict, code, "一号两点会让 /m/login 选点位变成运气问题")
	require.Zero(t, points.updCalls)
	require.Nil(t, users.created)
}

func TestBindVerifierRejectsUnknownPoint(t *testing.T) {
	points := &fakePointRepo{}
	users := &fakeUserRepo{}

	code, _ := bindVerifier(t, points, users, "999", `{"phone":"13900000007"}`)
	require.Equal(t, http.StatusNotFound, code)
}

func TestBindVerifierRejectsMalformedInput(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}

	cases := []struct {
		name string
		body string
	}{
		{"非数字手机号", `{"phone":"call-me"}`},
		{"过短手机号", `{"phone":"123"}`},
		{"口令过短", `{"phone":"13900000008","password":"short"}`},
		{"缺少手机号", `{}`},
	}
	for _, tc := range cases {
		users := &fakeUserRepo{}
		code, _ := bindVerifier(t, points, users, "1", tc.body)
		require.Equal(t, http.StatusBadRequest, code, tc.name)
		require.Nil(t, users.created, tc.name+"：失败时不能建账号")
	}
}

func TestBindVerifierRejectsAmbiguousPhone(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{findErr: errcode.ErrInvalidParam}

	code, _ := bindVerifier(t, points, users, "1", `{"phone":"13900000009"}`)
	require.Equal(t, http.StatusConflict, code, "同号多账号必须显式报冲突，不能 Random 挑一个")
}

func TestBindVerifierSurfacesInternalError(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{createErr: errors.New("db down")}

	code, _ := bindVerifier(t, points, users, "1", `{"phone":"13900000010"}`)
	require.Equal(t, http.StatusInternalServerError, code)
	require.Zero(t, points.updCalls, "建账号失败时不能把点位绑到一个不存在的用户上")
}

func TestBindVerifierRejectsNonNumericPointID(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}
	users := &fakeUserRepo{}

	code, _ := bindVerifier(t, points, users, "abc", `{"phone":"13900000011"}`)
	require.Equal(t, http.StatusBadRequest, code)
}

// ===== DELETE /admin/recovery-points/:id/verifier =====

type unbindResp struct {
	Code int `json:"code"`
	Data struct {
		Unbound        bool   `json:"unbound"`
		PreviousPhone  string `json:"previous_phone"`
		RecoveryPointID uint64 `json:"recovery_point_id"`
	} `json:"data"`
}

func unbindVerifier(t *testing.T, points *fakePointRepo, pointID string) (int, unbindResp) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := handler.NewVerifierAdminHandler(points, &fakeUserRepo{})
	r.DELETE("/api/v1/admin/recovery-points/:id/verifier", h.UnbindVerifier)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/recovery-points/"+pointID+"/verifier", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var parsed unbindResp
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w.Code, parsed
}

func TestUnbindVerifierClearsBothColumns(t *testing.T) {
	p := activePoint(4, "演示点")
	p.ContactPhone = "13900000001"
	p.ManagerUserID = 16
	points := &fakePointRepo{point: p}

	code, body := unbindVerifier(t, points, "4")

	require.Equal(t, http.StatusOK, code)
	require.True(t, body.Data.Unbound)
	require.Equal(t, "13900000001", body.Data.PreviousPhone, "解绑要回报之前绑的是谁，运营才知道撤掉的是哪个号")
	// 两列必须同时清空：只清一列会留下「手机号能登录但点位上找不到人」的悬空态。
	require.EqualValues(t, 0, points.updated["manager_user_id"])
	require.Equal(t, "", points.updated["contact_phone"])
}

// 幂等：本来就没绑时不该写库，也不该报错。
func TestUnbindVerifierIsIdempotentWhenNothingBound(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}

	code, body := unbindVerifier(t, points, "1")

	require.Equal(t, http.StatusOK, code)
	require.False(t, body.Data.Unbound)
	require.Equal(t, 0, points.updCalls)
}

func TestUnbindVerifierRejectsUnknownPoint(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}

	code, _ := unbindVerifier(t, points, "99")

	require.Equal(t, http.StatusNotFound, code)
}

func TestUnbindVerifierRejectsMalformedID(t *testing.T) {
	points := &fakePointRepo{point: activePoint(1, "东门回收点")}

	code, _ := unbindVerifier(t, points, "abc")

	require.Equal(t, http.StatusBadRequest, code)
}