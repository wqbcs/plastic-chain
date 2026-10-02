package region

import (
	"testing"
)

func TestProvinceByCode(t *testing.T) {
	tests := []struct {
		code     string
		wantName string
		wantOK   bool
	}{
		{"11", "北京市", true},
		{"33", "浙江省", true},
		{"99", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		info, ok := ProvinceByCode(tt.code)
		if ok != tt.wantOK {
			t.Errorf("ProvinceByCode(%q) ok = %v, want %v", tt.code, ok, tt.wantOK)
		}
		if ok && info.Name != tt.wantName {
			t.Errorf("ProvinceByCode(%q) name = %q, want %q", tt.code, info.Name, tt.wantName)
		}
	}
}

func TestNormalizeProvince(t *testing.T) {
	tests := []struct {
		name        string
		wantCode    string
		wantName    string
		wantOK      bool
	}{
		{"浙江省", "33", "浙江省", true},
		{"浙江", "33", "浙江省", true},
		{"未知省", "", Unknown, false},
	}
	for _, tt := range tests {
		code, name, ok := NormalizeProvince(tt.name)
		if ok != tt.wantOK {
			t.Errorf("NormalizeProvince(%q) ok = %v, want %v", tt.name, ok, tt.wantOK)
		}
		if ok && (code != tt.wantCode || name != tt.wantName) {
			t.Errorf("NormalizeProvince(%q) = (%q, %q), want (%q, %q)", tt.name, code, name, tt.wantCode, tt.wantName)
		}
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		wantCity string
		wantScene string
		wantLevel string
	}{
		{"校园点", "浙江省杭州市西湖区某学校", "杭州", SceneCampus, LevelUrban},
		{"社区点", "浙江省丽水市青田县某社区", "丽水", SceneCommunity, LevelCounty},
		{"乡镇点", "浙江省某乡镇某地址", "", SceneOther, LevelTownship},
		{"无匹配", "某未知地方", Unknown, SceneOther, LevelUrban},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := Parse(tt.name, tt.address)
			if res.City != tt.wantCity && tt.wantCity != "" {
				t.Errorf("City = %q, want %q", res.City, tt.wantCity)
			}
			if res.Scene != tt.wantScene {
				t.Errorf("Scene = %q, want %q", res.Scene, tt.wantScene)
			}
			if res.UrbanRural != tt.wantLevel {
				t.Errorf("UrbanRural = %q, want %q", res.UrbanRural, tt.wantLevel)
			}
		})
	}
}
