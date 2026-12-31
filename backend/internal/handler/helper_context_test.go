package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

func newCtxRaw(query string) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", query, nil)
	return c
}

func TestBomTenantID(t *testing.T) {
	assert.Equal(t, uint64(42), bomTenantID(newCtxRaw("/?tenant_id=42")))
	assert.Equal(t, uint64(0), bomTenantID(newCtxRaw("/")))
	assert.Equal(t, uint64(0), bomTenantID(newCtxRaw("/?tenant_id=abc")))
}

func TestBomPage(t *testing.T) {
	page, size := bomPage(newCtxRaw("/"))
	assert.Equal(t, 1, page)
	assert.Equal(t, 20, size)

	page, size = bomPage(newCtxRaw("/?page=3&page_size=30"))
	assert.Equal(t, 3, page)
	assert.Equal(t, 30, size)

	page, size = bomPage(newCtxRaw("/?page=-1&page_size=0"))
	assert.Equal(t, 1, page)
	assert.Equal(t, 20, size)

	page, size = bomPage(newCtxRaw("/?page=2&page_size=150"))
	assert.Equal(t, 2, page)
	assert.Equal(t, 20, size)
}

func TestParseIDParam(t *testing.T) {
	c := newCtxRaw("/")
	c.Params = gin.Params{{Key: "id", Value: "12"}}
	id, err := parseIDParam(c)
	assert.NoError(t, err)
	assert.Equal(t, uint64(12), id)

	c2 := newCtxRaw("/")
	c2.Params = gin.Params{{Key: "id", Value: "abc"}}
	_, err = parseIDParam(c2)
	assert.Error(t, err)
}

func TestParseUintParam(t *testing.T) {
	c := newCtxRaw("/")
	c.Params = gin.Params{{Key: "id", Value: "7"}}
	id, ok := parseUintParam(c, "id")
	assert.True(t, ok)
	assert.Equal(t, uint64(7), id)

	c2 := newCtxRaw("/")
	c2.Params = gin.Params{{Key: "id", Value: "0"}}
	_, ok = parseUintParam(c2, "id")
	assert.False(t, ok)

	c3 := newCtxRaw("/")
	c3.Params = gin.Params{{Key: "id", Value: "x"}}
	_, ok = parseUintParam(c3, "id")
	assert.False(t, ok)
}

func TestUserIDOf(t *testing.T) {
	c := newCtxRaw("/")
	c.Set("user_id", uint64(9))
	assert.Equal(t, uint64(9), userIDOf(c))

	assert.Equal(t, uint64(0), userIDOf(newCtxRaw("/")))

	c2 := newCtxRaw("/")
	c2.Set("user_id", "not-a-uint64")
	assert.Equal(t, uint64(0), userIDOf(c2))
}

func TestRequireUserID(t *testing.T) {
	c := newCtxRaw("/")
	c.Set("user_id", uint64(3))
	id, ok := requireUserID(c)
	assert.True(t, ok)
	assert.Equal(t, uint64(3), id)

	_, ok = requireUserID(newCtxRaw("/"))
	assert.False(t, ok)

	c2 := newCtxRaw("/")
	c2.Set("user_id", "str")
	_, ok = requireUserID(c2)
	assert.False(t, ok)
}

func TestMustUserID(t *testing.T) {
	c := newCtxRaw("/")
	c.Set("user_id", uint64(5))
	id, ok := mustUserID(c)
	assert.True(t, ok)
	assert.Equal(t, uint64(5), id)

	_, ok = mustUserID(newCtxRaw("/"))
	assert.False(t, ok)

	c2 := newCtxRaw("/")
	c2.Set("user_id", uint64(0))
	_, ok = mustUserID(c2)
	assert.False(t, ok)

	c3 := newCtxRaw("/")
	c3.Set("user_id", "str")
	_, ok = mustUserID(c3)
	assert.False(t, ok)
}

func TestBuildDPPJSONLD_Minimal(t *testing.T) {
	v := service.BatchPassportView{
		BatchNo:            "B-001",
		ProductName:        "再生板材",
		MaterialType:       "HDPE",
		RecycledContentPct: 85,
		CarbonFootprintKg:  12.5,
		Status:             "verified",
	}
	doc := buildDPPJSONLD(&v)

	assert.Equal(t, "dpp:DigitalProductPassport", doc["@type"])
	assert.Equal(t, "B-001", doc["batch_no"])
	assert.Equal(t, "HDPE", doc["material_type"])
	for _, k := range []string{"gtin", "registry_id", "certified", "cert_no", "cert_type", "system_boundary", "standard_version"} {
		_, ok := doc[k]
		assert.False(t, ok, "minimal view must omit %s", k)
	}
}

func TestBuildDPPJSONLD_Full(t *testing.T) {
	certified := true
	v := service.BatchPassportView{
		BatchNo:            "B-002",
		ProductName:        "再生颗粒",
		MaterialType:       "PET",
		RecycledContentPct: 70,
		CarbonFootprintKg:  3.2,
		ProductID:          "0123456789012",
		RegistryID:         "REG-1",
		Certified:          &certified,
		CertNo:             "C-9",
		CertType:           "chain-of-custody",
		Boundary:           "cradle-to-gate",
		StandardVersion:    "GB/T 24067-2024",
		Status:             "verified",
	}
	doc := buildDPPJSONLD(&v)

	assert.Equal(t, "0123456789012", doc["gtin"])
	assert.Equal(t, "REG-1", doc["registry_id"])
	assert.Equal(t, true, doc["certified"])
	assert.Equal(t, "C-9", doc["cert_no"])
	assert.Equal(t, "chain-of-custody", doc["cert_type"])
	assert.Equal(t, "cradle-to-gate", doc["system_boundary"])
	assert.Equal(t, "GB/T 24067-2024", doc["standard_version"])
}
