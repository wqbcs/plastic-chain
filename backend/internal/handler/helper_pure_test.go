package handler

import (
	"strings"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
)

func TestParseSupplyType(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantVal  string
		wantErr  bool
	}{
		{"partner pickup", "  partner_pickup ", model.SupplyTypePartnerPickup, false},
		{"virtual", "VIRTUAL", model.SupplyTypeVirtual, false},
		{"self op disabled", "SELF_OP", "", true},
		{"empty required", "", "", true},
		{"unknown invalid", "DROP_SHIP", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, errMsg := parseSupplyType(tc.raw)
			assert.Equal(t, tc.wantVal, val)
			if tc.wantErr {
				assert.NotEmpty(t, errMsg)
			} else {
				assert.Empty(t, errMsg)
			}
		})
	}
}

func TestParsePositiveInt(t *testing.T) {
	assert.Equal(t, 7, parsePositiveInt("7", 1))
	assert.Equal(t, 1, parsePositiveInt("", 1))
	assert.Equal(t, 1, parsePositiveInt("0", 1))
	assert.Equal(t, 1, parsePositiveInt("-3", 1))
	assert.Equal(t, 1, parsePositiveInt("abc", 1))
}

func TestPaginateGeneric(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	assert.Equal(t, []int{1, 2}, paginate(items, 1, 2))
	assert.Equal(t, []int{3, 4}, paginate(items, 2, 2))
	assert.Equal(t, []int{5}, paginate(items, 3, 2))
	assert.Equal(t, []int{}, paginate(items, 4, 2))
	assert.Equal(t, []int{}, paginate([]int(nil), 1, 2))
}

func TestTailOfOrderNo(t *testing.T) {
	assert.Equal(t, "WQP4EF", tailOfOrderNo("ORD-460005600-000068-WQP4EF"))
	assert.Equal(t, "", tailOfOrderNo(""))
	assert.Equal(t, "ABC", tailOfOrderNo("ABC"))
	assert.Equal(t, "ORD-1-", tailOfOrderNo("ORD-1-"))
}

func TestRandomCode(t *testing.T) {
	code, err := randomCode(6)
	assert.NoError(t, err)
	assert.Equal(t, 6, len(code))
	for _, r := range code {
		assert.Contains(t, pickupCodeAlphabet, string(r))
	}
	other, err := randomCode(6)
	assert.NoError(t, err)
	assert.NotEqual(t, code, other)
}

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"138 0000 0000":      "13800000000",
		"+86 138-0000-0000":  "+8613800000000",
		"(010) 1234-5678":    "01012345678",
		"86+138":             "86138",
	}
	for in, want := range cases {
		assert.Equal(t, want, normalizePhone(in))
	}
}

func TestIsPlausiblePhone(t *testing.T) {
	assert.True(t, isPlausiblePhone("13800000000"))
	assert.True(t, isPlausiblePhone("+8613800000000"))
	assert.False(t, isPlausiblePhone("1234"))
	assert.False(t, isPlausiblePhone(strings.Repeat("1", 21)))
	assert.False(t, isPlausiblePhone("13800abc00"))
	assert.False(t, isPlausiblePhone(""))
}

func TestGenerateVerifierPassword(t *testing.T) {
	pw := generateVerifierPassword()
	assert.Equal(t, 12, len(pw))
	alphabet := "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
	for _, r := range pw {
		assert.Contains(t, alphabet, string(r))
	}
	other := generateVerifierPassword()
	assert.NotEqual(t, pw, other)
}
