package service

import (
	"sort"
	"time"

	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/region"
)

// CoverageService builds the 区域覆盖矩阵 (S2) — the artifact that answers the
// 红旅赛道"实效性"评审问题：项目到底下沉到了多少个省 / 多少个地级市，多少
// 点位真的开在了校园、社区和乡镇，而不是只在一两个城市刷数据。
//
// 设计原则：
//
//   - **不臆测**。行政区划以 recovery_points 上的结构化列为单一真源，缺失时
//     才用 pkg/region 从自由文本地址兜底解析；两条路都失败就如实计入"未识别"，
//     并在结果里公开识别率(RecognitionRate)。评委最反感无佐证的数据，宁可
//     少报覆盖也不虚报。
//   - **可交叉核对**。重量/减碳/订单口径与证据包第一、三页完全一致（只统计
//     VERIFIED 订单），任何一页对不上都是致命扣分项。
type CoverageService struct {
	recoveryRepo *repository.RecoveryPointRepository
}

// NewCoverageService wires the coverage service.
func NewCoverageService(recoveryRepo *repository.RecoveryPointRepository) *CoverageService {
	return &CoverageService{recoveryRepo: recoveryRepo}
}

// ProvinceCoverage is one row of the province-level matrix.
type ProvinceCoverage struct {
	ProvinceCode string   `json:"province_code"`
	Province     string   `json:"province"`
	Cities       []string `json:"cities"`
	CityCount    int      `json:"city_count"`
	Points       int      `json:"points"`
	ActivePoints int      `json:"active_points"`
	Orders       int64    `json:"orders"`
	Verified     int64    `json:"verified"`
	WeightKg     float64  `json:"weight_kg"`
	CarbonKg     float64  `json:"carbon_kg"`
	// ContributorVisits 是**各点位内部去重后求和**的参与人次，不是去重人数：
	// 同一用户在两个点位投放会被计两次。平台级去重人数见证据包第一页
	// "周期内参与回收用户数(去重)"，两者口径不同，切勿混用。
	ContributorVisits int64 `json:"contributor_visits"`
}

// BucketCoverage is one row of a categorical breakdown (场景 / 城乡层级).
type BucketCoverage struct {
	Bucket   string  `json:"bucket"`
	Points   int     `json:"points"`
	Share    float64 `json:"share"` // 占全部点位的比例，0–1
	Orders   int64   `json:"orders"`
	Verified int64   `json:"verified"`
	WeightKg float64 `json:"weight_kg"`
	CarbonKg float64 `json:"carbon_kg"`
}

// PointCoverage is a single station row (evidence detail).
type PointCoverage struct {
	PointID    uint64  `json:"point_id"`
	Name       string  `json:"name"`
	Address    string  `json:"address"`
	Province   string  `json:"province"`
	City       string  `json:"city"`
	Scene      string  `json:"scene"`
	UrbanRural string  `json:"urban_rural"`
	Status     string  `json:"status"`
	Resolved   bool    `json:"resolved"`
	Source     string  `json:"source"` // 结构化字段 / 地址解析 / 未识别
	Orders     int64   `json:"orders"`
	Verified   int64   `json:"verified"`
	WeightKg   float64 `json:"weight_kg"`
	CarbonKg   float64 `json:"carbon_kg"`
}

// CoverageSummary holds the headline numbers judges read first.
type CoverageSummary struct {
	Start string `json:"start"`
	End   string `json:"end"`

	TotalPoints      int     `json:"total_points"`
	ResolvedPoints   int     `json:"resolved_points"`
	UnresolvedPoints int     `json:"unresolved_points"`
	RecognitionRate  float64 `json:"recognition_rate"` // 行政区划识别率，0–1

	ProvinceCount int `json:"province_count"`
	CityCount     int `json:"city_count"`

	// —— 控制总额 (control totals，S7 跨页对账) ——
	//
	// 这四个数是矩阵自己的"合计行"。此前本页没有合计行，任何人想拿它和证据包
	// 第一页交叉核对，只能自己把各行加起来——而各行是**已经取整过的**，误差会
	// 随行数线性累积，对账时就只能靠放宽容差来掩盖，等于把"表示误差"和"业务
	// 差异"混成一锅。
	//
	// 所以这里由未取整的原始值求和，**只在最后取整一次**：容差因此可以压到半分
	// 钱级别，任何超出的差额都必然是真实缺数据，而不是小数点。
	//
	// 注意：本页统计口径是"开在我们点位上的活动"。平台上还存在无点位归属的
	// 订单（未选点位 / 悬空引用），它们不在这里，也不该被偷偷塞进来——差额由
	// S7 对账表以具名调节项披露。详见 ReconciliationService。
	TotalOrders   int64   `json:"total_orders"`
	TotalVerified int64   `json:"total_verified"`
	TotalWeightKg float64 `json:"total_weight_kg"`
	TotalCarbonKg float64 `json:"total_carbon_kg"`

	CampusPoints    int `json:"campus_points"`
	CommunityPoints int `json:"community_points"`
	TownshipPoints  int `json:"township_points"`
	CountyPoints    int `json:"county_points"`
	// SinkingPoints = 县域 + 乡镇，即"下沉县域及以下"的点位数，
	// 这是红旅·实效性最直接的量化佐证。
	SinkingPoints int     `json:"sinking_points"`
	SinkingRate   float64 `json:"sinking_rate"`
}

// CoverageMatrix is the full S2 payload.
type CoverageMatrix struct {
	Summary   CoverageSummary    `json:"summary"`
	Provinces []ProvinceCoverage `json:"provinces"`
	Scenes    []BucketCoverage   `json:"scenes"`
	Levels    []BucketCoverage   `json:"levels"`
	Points    []PointCoverage    `json:"points"`
}

// Source labels for PointCoverage.Source.
const (
	sourceStructured = "结构化字段"
	sourceParsed     = "地址解析"
	sourceUnknown    = "未识别"
)

// resolvePoint derives the aggregation dimensions for one station.
// Structured columns win; pkg/region is only the fallback for legacy rows.
func resolvePoint(p repository.PointCoverageStat) (region.Result, string) {
	res := region.Result{Province: region.Unknown, City: region.Unknown}
	source := sourceStructured

	if pv, ok := region.ProvinceByCode(p.ProvinceCode); ok {
		res.ProvinceCode, res.Province, res.Resolved = pv.Code, pv.Name, true
	} else if code, name, ok := region.NormalizeProvince(p.Province); ok {
		res.ProvinceCode, res.Province, res.Resolved = code, name, true
	}
	if p.City != "" {
		res.City = p.City
	}
	res.Scene, res.UrbanRural = p.SceneType, p.UrbanRural

	if !res.Resolved || res.City == region.Unknown || res.Scene == "" || res.UrbanRural == "" {
		parsed := region.Parse(p.Name, p.Address)
		if !res.Resolved {
			res.ProvinceCode, res.Province, res.Resolved = parsed.ProvinceCode, parsed.Province, parsed.Resolved
			if parsed.Resolved {
				source = sourceParsed
			}
		}
		if res.City == region.Unknown {
			res.City = parsed.City
		}
		if res.Scene == "" {
			res.Scene = parsed.Scene
		}
		if res.UrbanRural == "" {
			res.UrbanRural = parsed.UrbanRural
		}
	}
	if !res.Resolved {
		source = sourceUnknown
	}
	return res, source
}

// BuildMatrix aggregates the coverage matrix for [start, end].
//
//	GET /api/v1/admin/competition/coverage-matrix
func (s *CoverageService) BuildMatrix(start, end time.Time) (*CoverageMatrix, error) {
	rows, err := s.recoveryRepo.CoverageStats(start, end)
	if err != nil {
		return nil, err
	}

	provAgg := map[string]*ProvinceCoverage{}
	provCities := map[string]map[string]struct{}{}
	sceneAgg := map[string]*BucketCoverage{}
	levelAgg := map[string]*BucketCoverage{}
	cityKeys := map[string]struct{}{}

	out := &CoverageMatrix{
		Summary: CoverageSummary{
			Start:       start.Format("2006-01-02"),
			End:         end.Format("2006-01-02"),
			TotalPoints: len(rows),
		},
		Points: make([]PointCoverage, 0, len(rows)),
	}

	bump := func(m map[string]*BucketCoverage, key string, r repository.PointCoverageStat) {
		b, ok := m[key]
		if !ok {
			b = &BucketCoverage{Bucket: key}
			m[key] = b
		}
		b.Points++
		b.Orders += r.Orders
		b.Verified += r.Verified
		b.WeightKg += r.WeightKg
		b.CarbonKg += r.CarbonKg
	}

	// 原始（未取整）累加器：控制总额只在循环结束后取整一次，见 CoverageSummary。
	var rawWeight, rawCarbon float64

	for _, r := range rows {
		res, source := resolvePoint(r)

		out.Summary.TotalOrders += r.Orders
		out.Summary.TotalVerified += r.Verified
		rawWeight += r.WeightKg
		rawCarbon += r.CarbonKg

		out.Points = append(out.Points, PointCoverage{
			PointID: r.PointID, Name: r.Name, Address: r.Address,
			Province: res.Province, City: res.City,
			Scene: res.Scene, UrbanRural: res.UrbanRural,
			Status: r.Status, Resolved: res.Resolved, Source: source,
			Orders: r.Orders, Verified: r.Verified,
			WeightKg: round2(r.WeightKg), CarbonKg: round2(r.CarbonKg),
		})

		if res.Resolved {
			out.Summary.ResolvedPoints++
		} else {
			out.Summary.UnresolvedPoints++
		}

		// —— 省级聚合（未识别单独成行，保持总数守恒）——
		key := res.ProvinceCode
		if key == "" {
			key = region.Unknown
		}
		pc, ok := provAgg[key]
		if !ok {
			pc = &ProvinceCoverage{ProvinceCode: res.ProvinceCode, Province: res.Province}
			provAgg[key] = pc
			provCities[key] = map[string]struct{}{}
		}
		pc.Points++
		if r.Status == "ACTIVE" {
			pc.ActivePoints++
		}
		pc.Orders += r.Orders
		pc.Verified += r.Verified
		pc.WeightKg += r.WeightKg
		pc.CarbonKg += r.CarbonKg
		pc.ContributorVisits += r.Contributors
		if res.City != region.Unknown && res.City != "" {
			provCities[key][res.City] = struct{}{}
			cityKeys[key+"/"+res.City] = struct{}{}
		}

		bump(sceneAgg, res.Scene, r)
		bump(levelAgg, res.UrbanRural, r)

		switch res.Scene {
		case region.SceneCampus:
			out.Summary.CampusPoints++
		case region.SceneCommunity:
			out.Summary.CommunityPoints++
		}
		switch res.UrbanRural {
		case region.LevelTownship:
			out.Summary.TownshipPoints++
		case region.LevelCounty:
			out.Summary.CountyPoints++
		}
	}

	// —— 汇总派生指标 ——
	sum := &out.Summary
	sum.TotalWeightKg, sum.TotalCarbonKg = round2(rawWeight), round2(rawCarbon)
	sum.SinkingPoints = sum.TownshipPoints + sum.CountyPoints
	if sum.TotalPoints > 0 {
		sum.RecognitionRate = rate(sum.ResolvedPoints, sum.TotalPoints)
		sum.SinkingRate = rate(sum.SinkingPoints, sum.TotalPoints)
	}
	sum.CityCount = len(cityKeys)
	for k := range provAgg {
		if k != region.Unknown {
			sum.ProvinceCount++
		}
	}

	// —— 输出排序：点位数降序 → 行政区划代码升序，保证结果确定可复现 ——
	out.Provinces = make([]ProvinceCoverage, 0, len(provAgg))
	for k, pc := range provAgg {
		cities := make([]string, 0, len(provCities[k]))
		for c := range provCities[k] {
			cities = append(cities, c)
		}
		sort.Strings(cities)
		pc.Cities, pc.CityCount = cities, len(cities)
		pc.WeightKg, pc.CarbonKg = round2(pc.WeightKg), round2(pc.CarbonKg)
		out.Provinces = append(out.Provinces, *pc)
	}
	sort.Slice(out.Provinces, func(i, j int) bool {
		if out.Provinces[i].Points != out.Provinces[j].Points {
			return out.Provinces[i].Points > out.Provinces[j].Points
		}
		return out.Provinces[i].ProvinceCode < out.Provinces[j].ProvinceCode
	})

	out.Scenes = flattenBuckets(sceneAgg, sum.TotalPoints, []string{
		region.SceneCampus, region.SceneCommunity, region.ScenePark,
		region.SceneBusiness, region.SceneOther,
	})
	out.Levels = flattenBuckets(levelAgg, sum.TotalPoints, []string{
		region.LevelTownship, region.LevelCounty, region.LevelUrban,
	})
	return out, nil
}

// flattenBuckets emits buckets in a fixed presentation order so the exported
// sheet and the API response never shuffle between calls. Buckets absent from
// the data are omitted; unexpected buckets are appended alphabetically.
func flattenBuckets(m map[string]*BucketCoverage, total int, order []string) []BucketCoverage {
	out := make([]BucketCoverage, 0, len(m))
	seen := map[string]bool{}
	appendBucket := func(k string) {
		b := m[k]
		b.Share = rate(b.Points, total)
		b.WeightKg, b.CarbonKg = round2(b.WeightKg), round2(b.CarbonKg)
		out = append(out, *b)
		seen[k] = true
	}
	for _, k := range order {
		if _, ok := m[k]; ok {
			appendBucket(k)
		}
	}
	rest := make([]string, 0)
	for k := range m {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		appendBucket(k)
	}
	return out
}

// rate returns n/total rounded to 4 decimals, guarding division by zero.
func rate(n, total int) float64 {
	if total <= 0 {
		return 0
	}
	return float64(int(float64(n)/float64(total)*10000+0.5)) / 10000
}
