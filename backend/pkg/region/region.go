package region

import (
	"strings"
)

// Unknown is the sentinel value for unrecognized regions.
const Unknown = "未知"

// Scene constants.
const (
	SceneCampus   = "校园"
	SceneCommunity = "社区"
	ScenePark     = "园区"
	SceneBusiness = "商业"
	SceneOther    = "其他"
)

// Level constants.
const (
	LevelTownship = "乡镇"
	LevelCounty   = "县城"
	LevelUrban    = "城市"
)

// ProvinceInfo holds parsed province information.
type ProvinceInfo struct {
	Code string
	Name string
}

// Result holds the parsed region information for a point.
type Result struct {
	ProvinceCode string
	Province     string
	City         string
	Scene        string
	UrbanRural   string
	Resolved     bool
}

// provinceMap maps province names/codes to standardized info.
var provinceMap = map[string]ProvinceInfo{
	"北京": {Code: "11", Name: "北京市"},
	"上海": {Code: "31", Name: "上海市"},
	"广东": {Code: "44", Name: "广东省"},
	"浙江": {Code: "33", Name: "浙江省"},
	"江苏": {Code: "32", Name: "江苏省"},
	"山东": {Code: "37", Name: "山东省"},
	"河南": {Code: "41", Name: "河南省"},
	"四川": {Code: "51", Name: "四川省"},
	"湖北": {Code: "42", Name: "湖北省"},
	"湖南": {Code: "43", Name: "湖南省"},
	"福建": {Code: "35", Name: "福建省"},
	"安徽": {Code: "34", Name: "安徽省"},
	"河北": {Code: "13", Name: "河北省"},
	"辽宁": {Code: "21", Name: "辽宁省"},
	"陕西": {Code: "61", Name: "陕西省"},
	"山西": {Code: "14", Name: "山西省"},
	"江西": {Code: "36", Name: "江西省"},
	"云南": {Code: "53", Name: "云南省"},
	"贵州": {Code: "52", Name: "贵州省"},
	"吉林": {Code: "22", Name: "吉林省"},
	"黑龙江": {Code: "23", Name: "黑龙江省"},
	"广西": {Code: "45", Name: "广西壮族自治区"},
	"内蒙古": {Code: "15", Name: "内蒙古自治区"},
	"新疆": {Code: "65", Name: "新疆维吾尔自治区"},
	"西藏": {Code: "54", Name: "西藏自治区"},
	"宁夏": {Code: "64", Name: "宁夏回族自治区"},
	"海南": {Code: "46", Name: "海南省"},
	"天津": {Code: "12", Name: "天津市"},
	"重庆": {Code: "50", Name: "重庆市"},
}

// ProvinceByCode looks up a province by its numeric code.
func ProvinceByCode(code string) (ProvinceInfo, bool) {
	for _, info := range provinceMap {
		if info.Code == code {
			return info, true
		}
	}
	return ProvinceInfo{}, false
}

// NormalizeProvince attempts to normalize a province name to a standard form.
func NormalizeProvince(name string) (code, standardized string, ok bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", Unknown, false
	}
	if info, exists := provinceMap[name]; exists {
		return info.Code, info.Name, true
	}
	// Try partial match
	for k, v := range provinceMap {
		if strings.Contains(name, k) || strings.Contains(k, name) {
			return v.Code, v.Name, true
		}
	}
	return "", Unknown, false
}

// Parse attempts to extract region information from a name and address string.
func Parse(name, address string) Result {
	res := Result{Province: Unknown, City: Unknown}

	// Try to extract province from address
	for provName, info := range provinceMap {
		if strings.Contains(address, provName) || strings.Contains(name, provName) {
			res.ProvinceCode = info.Code
			res.Province = info.Name
			res.Resolved = true
			break
		}
	}

	// Extract city from address if province was resolved
	if res.Resolved {
		// Common Zhejiang cities
		cityKeywords := map[string]string{
			"杭州": "杭州", "湖州": "湖州", "嘉兴": "嘉兴", "宁波": "宁波",
			"绍兴": "绍兴", "金华": "金华", "衢州": "衢州", "舟山": "舟山",
			"台州": "台州", "丽水": "丽水", "温州": "温州",
		}
		for city, displayName := range cityKeywords {
			if strings.Contains(address, city) {
				res.City = displayName
				break
			}
		}
		if res.City == Unknown {
			// Try to extract from structured fields
			if res.Province == "浙江省" {
				res.City = Unknown // Keep default
			}
		}
	}

	// Extract scene type from keywords
	switch {
	case strings.Contains(address, "学校") || strings.Contains(name, "学校"):
		res.Scene = SceneCampus
	case strings.Contains(address, "社区") || strings.Contains(name, "社区"):
		res.Scene = SceneCommunity
	case strings.Contains(address, "园区") || strings.Contains(name, "园区"):
		res.Scene = ScenePark
	case strings.Contains(address, "商业") || strings.Contains(name, "商业"):
		res.Scene = SceneBusiness
	default:
		res.Scene = SceneOther
	}

	// Extract urban/rural level
	switch {
	case strings.Contains(address, "乡镇") || strings.Contains(name, "乡镇") ||
		strings.Contains(address, "镇") || strings.Contains(name, "镇"):
		res.UrbanRural = LevelTownship
	case strings.Contains(address, "县") || strings.Contains(name, "县"):
		res.UrbanRural = LevelCounty
	case strings.Contains(address, "城") || strings.Contains(name, "城"):
		res.UrbanRural = LevelCounty
	default:
		res.UrbanRural = LevelUrban
	}

	return res
}
