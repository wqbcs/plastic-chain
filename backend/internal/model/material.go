package model

import "strings"

// 塑料材质编码词汇表，与 ai-inference/app/models.py 的 PlasticMaterialType 同源：
// PET / HDPE / PVC / LDPE / PP / PS / OTHER / MIXED。
//
// 为什么要在后端集中一份：识别服务输出、点位 `accepted_materials`、派单过滤
// 三处必须用同一套编码，否则「用户拿 PP，被派到只收 PET 的点」这类错误会
// 藏在字符串比较里，永远查不出来。
var knownMaterialCodes = map[string]bool{
	"PET":  true,
	"HDPE": true,
	"PVC":  true,
	"LDPE": true,
	"PP":   true,
	"PS":   true,
}

// ambiguousMaterialCodes 是「说了等于没说」的编码：混合/其他无法判断点位收不收，
// 拿它去过滤只会误伤，因此一律不拦。
var ambiguousMaterialCodes = map[string]bool{
	"OTHER": true,
	"MIXED": true,
}

// NormalizeMaterial 把外部传入的材质串规整成大写编码；无法识别时返回空串。
func NormalizeMaterial(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// MaterialKnown 判断编码是否属于「可以拿来筛点位」的确定材质。
func MaterialKnown(code string) bool {
	return knownMaterialCodes[NormalizeMaterial(code)]
}

// acceptsMaterials 解析逗号分隔的接收清单为集合。
//
// 分隔符兼容中文逗号/分号/空白：管理端手填时这几种都出现过，一个字符不一致
// 就整条清单失效，比不校验还糟。
func acceptsMaterials(list string) map[string]bool {
	set := map[string]bool{}
	for _, token := range strings.FieldsFunc(list, func(r rune) bool {
		switch r {
		case ',', '，', ';', '；', ' ', '\t', '\n':
			return true
		}
		return false
	}) {
		code := NormalizeMaterial(token)
		if code != "" {
			set[code] = true
		}
	}
	return set
}

// AcceptsMaterial 判断该点位能否接收给定材质。
//
// 三条放行规则，都是「宁可放行也不误伤」：
//   - 点位没登记接收清单（空串）→ 放行。未登记不等于不收，拦下去等于把
//     所有存量点位一次性下线；
//   - 材质为空 / OTHER / MIXED / 不在词汇表 → 放行。信息不足时不做判断；
//   - 其余情况严格比对编码集合。
func (p *RecoveryPoint) AcceptsMaterial(material string) bool {
	if p == nil {
		return false
	}
	code := NormalizeMaterial(material)
	if code == "" || ambiguousMaterialCodes[code] || !knownMaterialCodes[code] {
		return true
	}
	set := acceptsMaterials(p.AcceptedMaterials)
	if len(set) == 0 {
		return true
	}
	return set[code]
}
