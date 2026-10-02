package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/xuri/excelize/v2"
)

// EvidenceService builds the competition "佐证材料包" (evidence package) — the
// single artifact judges require to verify a project's real-world impact. It
// aggregates platform KPIs for a reporting window and packages them into a ZIP
// containing a 5-sheet Excel workbook, a methodology note and an evidence
// checklist mapped to the 挑战杯 / 互联网+ 评审 dimensions.
type EvidenceService struct {
	recyclingRepo *repository.RecyclingOrderRepository
	certRepo      *repository.CertRecordRepository
	pointsRepo    *repository.PointsTransactionRepository
	recoveryRepo  *repository.RecoveryPointRepository
	userRepo      *repository.UserRepository
	carbonRepo    *repository.CarbonRepository
	coverage      *CoverageService
	application   *ApplicationService
	talent        *TalentService
	ip            *IPService
	evidence      *ExternalEvidenceService
}

// WithCoverage attaches the S2 coverage matrix builder so the workbook can
// carry sheet 六（区域覆盖与下沉实效）. Kept as an optional collaborator rather
// than a constructor arg so existing callers/tests keep compiling; when nil the
// sheet is simply omitted instead of exporting a half-filled page.
func (s *EvidenceService) WithCoverage(c *CoverageService) *EvidenceService {
	s.coverage = c
	return s
}

// WithApplication attaches the S1 申报书数据页 builder so the workbook can carry
// sheets 七（可回溯指标 + 月度趋势）and 八（数据可信度体检）.
//
// Bundling the application sheet *inside* the evidence package is deliberate:
// both artifacts are then generated from one snapshot in one request, so the
// numbers a team types into the form and the numbers a judge audits cannot
// have been taken on different days. Same optional-collaborator pattern as
// WithCoverage — nil means "omit the sheets", never "export zeros".
func (s *EvidenceService) WithApplication(a *ApplicationService) *EvidenceService {
	s.application = a
	return s
}

// WithTalent attaches the S6 育人成效与团队效能 builder (sheet 九).
//
// Same optional-collaborator contract: nil omits the sheet entirely rather
// than exporting an empty roster. A blank 团队 page reads as "this team has
// no members", which is worse than not shipping the page at all.
func (s *EvidenceService) WithTalent(t *TalentService) *EvidenceService {
	s.talent = t
	return s
}

// WithIP attaches the S3 知识产权佐证合规台账 builder (sheet 十).
//
// Same optional-collaborator contract. Note the asymmetry with the other
// sheets: an *empty* IP ledger is still worth exporting, because "本项目暂无
// 已授权知识产权" is a legitimate and defensible statement, whereas an empty
// roster is not. So the sheet is written whenever the collaborator is wired,
// even if there are zero records.
func (s *EvidenceService) WithIP(ip *IPService) *EvidenceService {
	s.ip = ip
	return s
}

// WithEvidence attaches the S4 外部佐证核对 builder (sheet 十一).
//
// This is the only sheet in the workbook whose subject matter the platform did
// not produce: stamped 单位证明, 试点报告, 媒体报道. Shipping it *inside* the
// same package as the platform figures is the entire point — a judge holding
// sheet 一 and sheet 十一 side by side is exactly the cross-check that 章程
// 第二十六条's 30-day challenge window invites anyone to perform, so the team
// should have performed it first.
//
// Same optional-collaborator contract, with the same asymmetry as WithIP: an
// empty ledger still exports, because "尚未归集外部佐证" is a statement a team
// can defend, while silently dropping the page looks like concealment.
func (s *EvidenceService) WithEvidence(e *ExternalEvidenceService) *EvidenceService {
	s.evidence = e
	return s
}

// NewEvidenceService wires the evidence service.
func NewEvidenceService(
	recyclingRepo *repository.RecyclingOrderRepository,
	certRepo *repository.CertRecordRepository,
	pointsRepo *repository.PointsTransactionRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	userRepo *repository.UserRepository,
	carbonRepo *repository.CarbonRepository,
) *EvidenceService {
	return &EvidenceService{
		recyclingRepo: recyclingRepo,
		certRepo:      certRepo,
		pointsRepo:    pointsRepo,
		recoveryRepo:  recoveryRepo,
		userRepo:      userRepo,
		carbonRepo:    carbonRepo,
	}
}

// EvidencePackage is the in-memory ZIP bundle returned to the caller.
type EvidencePackage struct {
	Filename string
	Bytes    []byte
}

// BuildPackage aggregates KPIs for [start, end] and produces a ZIP containing
// the 5-sheet evidence workbook plus methodology + checklist markdown.
//
//	GET /api/v1/admin/competition/evidence-package
func (s *EvidenceService) BuildPackage(start, end time.Time, contestName string) (*EvidencePackage, error) {
	if contestName == "" {
		contestName = "未命名赛事"
	}

	// ---- 1. Aggregate KPIs (single真源: repository 层) ----
	totalUsers, err := s.userRepo.CountAll()
	if err != nil {
		return nil, err
	}
	totalPoints, err := s.recoveryRepo.CountAll()
	if err != nil {
		return nil, err
	}
	ordersInWindow, err := s.recyclingRepo.CountByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	verifiedOrdersInWindow, err := s.recyclingRepo.VerifiedCountByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	verifiedWeight, verifiedCarbon, err := s.recyclingRepo.VerifiedWeightCarbonByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	contributors, err := s.recyclingRepo.DistinctContributorsByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	cumulativeWeight, cumulativeCarbon, err := s.recyclingRepo.SumVerified()
	if err != nil {
		return nil, err
	}
	pointsIssued, err := s.pointsRepo.SumEarnByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	certsInWindow, err := s.certRepo.CountByDateRange(start, end)
	if err != nil {
		return nil, err
	}

	// ---- 2. Build the 5-sheet workbook ----
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	if err := f.SetSheetName("Sheet1", "一、项目概况与核心指标"); err != nil {
		return nil, err
	}
	s.writeOverview(f, "一、项目概况与核心指标", contestName, start, end, []kv{
		{"统计周期", fmt.Sprintf("%s ~ %s", start.Format("2006-01-02"), end.Format("2006-01-02"))},
		{"平台累计注册用户数", totalUsers},
		{"累计回收点数量", totalPoints},
		{"周期内回收订单数", ordersInWindow},
		{"周期内核证回收重量(kg)", round2(verifiedWeight)},
		{"周期内核证减碳量(kgCO2e)", round2(verifiedCarbon)},
		{"周期内回收订单数(提交)", ordersInWindow},
		{"周期内已核证订单数", verifiedOrdersInWindow},
		{"周期内参与回收用户数(去重)", contributors},
		{"平台累计核证回收重量(kg)", round2(cumulativeWeight)},
		{"平台累计核证减碳量(kgCO2e)", round2(cumulativeCarbon)},
		{"周期内发放激励积分(分)", pointsIssued},
		{"周期内链上存证数量", certsInWindow},
	})

	// Sheet 2: order detail — page through ALL orders in the window so the
	// evidence sheet is complete. An arbitrary hard cap (e.g. 2000) would
	// silently truncate the pack and undermine its credibility as proof.
	const orderPageSize = 2000
	orders := make([]model.RecyclingOrder, 0, orderPageSize)
	for page := 1; ; page++ {
		batch, _, err := s.recyclingRepo.ListByDateRange(start, end, page, orderPageSize)
		if err != nil {
			return nil, err
		}
		orders = append(orders, batch...)
		if len(batch) < orderPageSize {
			break
		}
	}
	orderRows := make([][]interface{}, 0, len(orders))
	for _, o := range orders {
		aiConf := ""
		if o.AIConfidence != nil {
			aiConf = fmt.Sprintf("%.3f", *o.AIConfidence)
		}
		orderRows = append(orderRows, []interface{}{
			o.ID, o.UserId, o.RecoveryPointID, o.MaterialType,
			round2(o.WeightKg), round2(o.CarbonReductionKg), aiConf,
			o.Status, o.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	s.writeTable(f, "二、回收订单明细",
		[]string{"订单ID", "用户ID", "回收点ID", "材质", "重量(kg)", "减碳(kg)", "AI置信度", "状态", "创建时间"},
		orderRows)

	// Sheet 3: carbon + SDG mapping
	equivs, err := s.carbonRepo.ListEquivalences()
	if err != nil {
		return nil, err
	}
	equivRows := make([][]interface{}, 0, len(equivs))
	for _, e := range equivs {
		if e.Factor <= 0 || verifiedCarbon <= 0 {
			continue
		}
		equivRows = append(equivRows, []interface{}{
			e.Name, e.Unit, round2(verifiedCarbon / float64(e.Factor)), e.SourceName,
		})
	}
	s.writeTable(f, "三、碳减排与生态文明效益",
		[]string{"等价物", "单位", "周期内当量", "数据来源"},
		equivRows)
	s.writeSDG(f, "三、碳减排与生态文明效益", verifiedCarbon)

	// Sheet 4: IP / qualification (on-chain certs + soft-IP placeholders)
	certs, _, err := s.certRepo.ListByDateRange(start, end, 1, 500)
	if err != nil {
		return nil, err
	}
	certRows := make([][]interface{}, 0, len(certs))
	for _, c := range certs {
		certRows = append(certRows, []interface{}{
			c.CertNo, c.SubjectType, c.SubjectName, round2(c.CarbonKg),
			c.IssuedAt.Format("2006-01-02"), c.VerifyUrl,
		})
	}
	s.writeTable(f, "四、知识产权与资质成果",
		[]string{"存证编号", "主体类型", "主体名称", "减碳(kg)", "签发日期", "核验URL"},
		certRows)
	s.writeIPNote(f, "四、知识产权与资质成果")

	// Sheet 5: evidence checklist mapped to judging dimensions
	s.writeChecklist(f, "五、赛事佐证材料清单", contestName)

	// Sheet 6 (S2): 区域覆盖矩阵 — 红旅·实效性要求的"下沉证明"。
	var coverage *CoverageMatrix
	if s.coverage != nil {
		coverage, err = s.coverage.BuildMatrix(start, end)
		if err != nil {
			return nil, err
		}
		s.writeCoverage(f, "六、区域覆盖与下沉实效", coverage)
	}

	// Sheets 7-8 (S1): 申报书数据页 + 数据可信度体检。
	var appSheet *ApplicationSheet
	if s.application != nil {
		appSheet, err = s.application.BuildSheet(start, end, contestName)
		if err != nil {
			return nil, err
		}
		s.writeApplication(f, "七、申报书数据页", appSheet)
		s.writeIntegrity(f, "八、数据可信度体检", appSheet)
	}

	// Sheet 9 (S6): 育人成效与团队效能。
	var talentReport *TalentReport
	if s.talent != nil {
		talentReport, err = s.talent.BuildReport(start, end)
		if err != nil {
			return nil, err
		}
		s.writeTalent(f, "九、育人成效与团队效能", talentReport)
	}

	// Sheet 10 (S3): 知识产权佐证合规台账。Not window-filtered — an IP granted
	// last year is still evidence this year.
	var ipLedger *IPLedger
	if s.ip != nil {
		ipLedger, err = s.ip.BuildLedger()
		if err != nil {
			return nil, err
		}
		s.writeIP(f, "十、知识产权佐证台账", ipLedger)
	}

	// Sheet 11 (S4): 外部佐证真实性核对. Deliberately not window-filtered — each
	// document carries its own scope, and re-cutting a 单位证明 to the package's
	// reporting window would reconcile it against a period it never claimed.
	var evLedger *ExternalEvidenceLedger
	if s.evidence != nil {
		evLedger, err = s.evidence.BuildLedger()
		if err != nil {
			return nil, err
		}
		s.writeExternalEvidence(f, "十一、外部佐证核对", evLedger)
	}

	// ---- 3. Render workbook to buffer ----
	var xlsxBuf bytes.Buffer
	if err := f.Write(&xlsxBuf); err != nil {
		return nil, err
	}

	// ---- 4. Bundle into ZIP with methodology + checklist markdown ----
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	if err := writeZipFile(zw, "赛事举证数据包.xlsx", xlsxBuf.Bytes()); err != nil {
		return nil, err
	}
	if err := writeZipFile(zw, "方法学说明.md", []byte(methodologyMarkdown(contestName, start, end, verifiedCarbon))); err != nil {
		return nil, err
	}
	if err := writeZipFile(zw, "佐证材料清单.md", []byte(checklistMarkdown(contestName))); err != nil {
		return nil, err
	}
	if coverage != nil {
		if err := writeZipFile(zw, "区域覆盖说明.md", []byte(coverageMarkdown(coverage))); err != nil {
			return nil, err
		}
	}
	if appSheet != nil {
		if err := writeZipFile(zw, "申报书数据页填写指引.md", []byte(applicationMarkdown(appSheet))); err != nil {
			return nil, err
		}
	}
	if talentReport != nil {
		if err := writeZipFile(zw, "育人成效与团队效能说明.md", []byte(talentMarkdown(talentReport))); err != nil {
			return nil, err
		}
	}
	if ipLedger != nil {
		if err := writeZipFile(zw, "知识产权佐证说明.md", []byte(ipMarkdown(ipLedger))); err != nil {
			return nil, err
		}
	}
	if evLedger != nil {
		if err := writeZipFile(zw, "外部佐证核对说明.md", []byte(externalEvidenceMarkdown(evLedger))); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	fn := fmt.Sprintf("塑链-赛事举证数据包-%s.zip", end.Format("20060102"))
	return &EvidencePackage{Filename: fn, Bytes: zipBuf.Bytes()}, nil
}

// ---- workbook helpers ----

type kv struct {
	K string
	V interface{}
}

func (s *EvidenceService) writeOverview(f *excelize.File, sheet, contest string, start, end time.Time, data []kv) {
	_ = f.SetCellValue(sheet, "A1", fmt.Sprintf("塑链 · 赛事举证数据包 — %s", contest))
	_ = f.SetCellValue(sheet, "A2", fmt.Sprintf("统计周期：%s ~ %s   生成时间：%s",
		start.Format("2006-01-02"), end.Format("2006-01-02"), time.Now().Format("2006-01-02 15:04:05")))
	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = f.SetCellValue(sheet, "A4", "指标")
	_ = f.SetCellValue(sheet, "B4", "数值")
	_ = f.SetCellStyle(sheet, "A4", "B4", headerStyle)
	r := 5
	for _, d := range data {
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", r), d.K)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", r), d.V)
		r++
	}
}

func (s *EvidenceService) writeTable(f *excelize.File, sheet string, headers []string, rows [][]interface{}) {
	if len(headers) == 0 {
		return
	}
	if _, err := f.NewSheet(sheet); err != nil {
		return
	}
	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for c, h := range headers {
		axis, _ := excelize.CoordinatesToCellName(c+1, 1)
		_ = f.SetCellValue(sheet, axis, h)
		_ = f.SetCellStyle(sheet, axis, axis, headerStyle)
	}
	for i, row := range rows {
		for c, v := range row {
			axis, _ := excelize.CoordinatesToCellName(c+1, i+2)
			_ = f.SetCellValue(sheet, axis, v)
		}
	}
}

func (s *EvidenceService) writeSDG(f *excelize.File, sheet string, carbonKg float64) {
	const sdgBlock = "\n\n【联合国可持续发展目标(SDG)关联映射】\n" +
		"· SDG 12 负责任消费和生产：平台推动塑料回收再生的闭环模式，直接减少原生塑料生产。\n" +
		"· SDG 13 气候行动：周期内核证减碳 %.2f kgCO2e，量化贡献于碳达峰碳中和。\n" +
		"· SDG 11 可持续城市与社区：回收点下沉社区/校园，提升城市固废治理效率。\n" +
		"· SDG 8 体面劳动与经济增长：碳积分激励 + 回收点运营，间接带动就业与绿色消费。\n" +
		"· SDG 15 陆地生物：减少塑料泄漏对土壤与生物多样性的危害。\n"
	axis := "H1"
	_ = f.SetCellValue(sheet, axis, fmt.Sprintf(sdgBlock, carbonKg))
}

func (s *EvidenceService) writeIPNote(f *excelize.File, sheet string) {
	const note = "\n\n【知识产权与资质成果说明】\n" +
		"· 已上线：链上存证系统(CertRecord)，为每一笔核证回收生成不可篡改凭证(见上方明细)。\n" +
		"· 建议申报软件著作权：①塑链 AI 材质识别与分类系统 ②塑链循环数字孪生与碳核算系统。\n" +
		"· 建议布局专利：基于 YOLOv8 的回收物材质实时识别方法、面向社区微循环的分布式调度算法。\n" +
		"· 荣誉奖项：见团队提报的获奖证书扫描件(本系统导出数据为客观佐证，奖项需团队另行归集)。\n"
	_ = f.SetCellValue(sheet, "H2", note)
}

// writeCoverage renders sheet 六: the province matrix, the scene / urban-rural
// breakdowns and a per-station detail block, followed by a scope note.
func (s *EvidenceService) writeCoverage(f *excelize.File, sheet string, m *CoverageMatrix) {
	sum := m.Summary
	rows := [][]interface{}{
		{"统计周期", fmt.Sprintf("%s ~ %s", sum.Start, sum.End), "", "", "", "", "", ""},
		{"回收点总数", sum.TotalPoints, "覆盖省级行政区", sum.ProvinceCount, "覆盖地级行政区", sum.CityCount, "", ""},
		{"校园点位", sum.CampusPoints, "社区点位", sum.CommunityPoints, "乡镇点位", sum.TownshipPoints, "县域点位", sum.CountyPoints},
		{"下沉县域及以下点位", sum.SinkingPoints, "下沉占比", pct(sum.SinkingRate), "行政区划识别率", pct(sum.RecognitionRate), "未识别点位", sum.UnresolvedPoints},
		{},
		{"【一】省级覆盖矩阵"},
		{"省级行政区", "区划代码", "覆盖地级市数", "回收点数", "在营点数", "订单数", "核证订单", "核证重量(kg)", "核证减碳(kg)", "参与人次", "覆盖地级市"},
	}
	for _, p := range m.Provinces {
		rows = append(rows, []interface{}{
			p.Province, p.ProvinceCode, p.CityCount, p.Points, p.ActivePoints,
			p.Orders, p.Verified, p.WeightKg, p.CarbonKg, p.ContributorVisits,
			strings.Join(p.Cities, "、"),
		})
	}

	rows = append(rows, []interface{}{}, []interface{}{"【二】投放场景分布（校园 / 社区 / 园区 / 商圈）"},
		[]interface{}{"场景", "回收点数", "占比", "订单数", "核证订单", "核证重量(kg)", "核证减碳(kg)"})
	for _, b := range m.Scenes {
		rows = append(rows, []interface{}{b.Bucket, b.Points, pct(b.Share), b.Orders, b.Verified, b.WeightKg, b.CarbonKg})
	}

	rows = append(rows, []interface{}{}, []interface{}{"【三】城乡下沉层级（乡镇 / 县域 / 城区）"},
		[]interface{}{"层级", "回收点数", "占比", "订单数", "核证订单", "核证重量(kg)", "核证减碳(kg)"})
	for _, b := range m.Levels {
		rows = append(rows, []interface{}{b.Bucket, b.Points, pct(b.Share), b.Orders, b.Verified, b.WeightKg, b.CarbonKg})
	}

	rows = append(rows, []interface{}{}, []interface{}{"【四】回收点明细（逐点可核查）"},
		[]interface{}{"点位ID", "名称", "地址", "省", "市", "场景", "层级", "状态", "区划来源", "订单数", "核证订单", "核证重量(kg)", "核证减碳(kg)"})
	for _, p := range m.Points {
		rows = append(rows, []interface{}{
			p.PointID, p.Name, p.Address, p.Province, p.City, p.Scene, p.UrbanRural,
			p.Status, p.Source, p.Orders, p.Verified, p.WeightKg, p.CarbonKg,
		})
	}

	if _, err := f.NewSheet(sheet); err != nil {
		return
	}
	for i, row := range rows {
		for c, v := range row {
			axis, _ := excelize.CoordinatesToCellName(c+1, i+1)
			_ = f.SetCellValue(sheet, axis, v)
		}
	}
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = f.SetCellStyle(sheet, "A1", "A1", bold)

	// 口径声明必须随表走：一张没有口径说明的覆盖表在评审眼里等于无效佐证。
	note := "【口径说明】\n" +
		"· 行政区划优先取回收点结构化字段(province/city)，缺失时由地址解析兜底；两者均失败即计入“未识别”，不做任何推测填充。\n" +
		"· 识别率已在上方公示，未识别点位仍计入点位总数，保证与第一页“累计回收点数量”一致。\n" +
		"· 重量/减碳/核证订单仅统计 VERIFIED 订单，口径与第一、三页完全一致，可逐页交叉核对。\n" +
		"· “参与人次”为各点位内部去重后求和，同一用户在多个点位投放会被重复计数；\n" +
		"  平台级去重人数请看第一页“周期内参与回收用户数(去重)”，两者口径不同，不可混用。\n" +
		"· 零订单点位同样列出：点位存在本身即为覆盖佐证，剔除会低估下沉广度并与第一页对不上。\n"
	_ = f.SetCellValue(sheet, "N1", note)
}

// pct renders a 0–1 ratio as a percentage string with one decimal.
func pct(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }

// writeApplication renders sheet 七: every figure destined for the application
// form, each with its取数来源 / 计算公式 / 跨页对账位置, followed by the monthly
// trend table and the auto-drafted 项目简介.
//
// The provenance columns are the point of the sheet. A number without a
// formula is something a team has to defend from memory during Q&A; a number
// with one is something they can point at.
func (s *EvidenceService) writeApplication(f *excelize.File, sheet string, a *ApplicationSheet) {
	if a == nil {
		return
	}
	rows := make([][]interface{}, 0, len(a.Metrics))
	for _, m := range a.Metrics {
		rows = append(rows, []interface{}{m.Label, m.Display, m.Unit, m.Source, m.Formula, m.CrossRef})
	}
	s.writeTable(f, sheet,
		[]string{"申报书指标", "填报值", "单位", "取数来源", "计算口径", "跨页对账位置"},
		rows)

	// Monthly trend, offset below the metric block so both fit on one page.
	base := len(rows) + 3
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", base), "月度趋势（含无业务月份，如实显示为 0）")
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", base), fmt.Sprintf("A%d", base), bold)
	header := []string{"月份", "订单数", "核证订单数", "核证重量(kg)", "核证减碳(kg)", "新增用户数"}
	for c, h := range header {
		axis, _ := excelize.CoordinatesToCellName(c+1, base+1)
		_ = f.SetCellValue(sheet, axis, h)
		_ = f.SetCellStyle(sheet, axis, axis, bold)
	}
	for i, m := range a.Monthly {
		vals := []interface{}{m.Month, m.Orders, m.Verified, m.WeightKg, m.CarbonKg, m.NewUsers}
		for c, v := range vals {
			axis, _ := excelize.CoordinatesToCellName(c+1, base+2+i)
			_ = f.SetCellValue(sheet, axis, v)
		}
	}

	_ = f.SetCellValue(sheet, "H1", "【项目简介数据草稿（须由团队补充主观陈述后使用）】\n\n"+a.Narrative)
	_ = f.SetCellValue(sheet, "H3", "【口径声明】\n"+strings.Join(a.Notes, "\n· "))
}

// writeIntegrity renders sheet 八: the data-credibility health check.
//
// This sheet is unusual in that it is written *for the team, not the judge* —
// it is the pre-flight checklist that catches "这些数字看着像编的" before a
// reviewer says it out loud. It is still shipped inside the package because
// hiding a self-audit and then being caught is far worse than disclosing it.
func (s *EvidenceService) writeIntegrity(f *excelize.File, sheet string, a *ApplicationSheet) {
	if a == nil {
		return
	}
	rows := make([][]interface{}, 0, len(a.Integrity.Findings))
	for _, fd := range a.Integrity.Findings {
		rows = append(rows, []interface{}{
			fd.Name, string(fd.Level), fd.StatisticName, fd.Statistic,
			fd.SampleSize, fd.Summary, fd.Detail, fd.Reference,
		})
	}
	s.writeTable(f, sheet,
		[]string{"检查项", "结论", "统计量", "取值", "样本量", "一句话结论", "解读与建议", "方法出处"},
		rows)

	base := len(rows) + 3
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", base), "Benford 首位数字分布（观测 vs 理论）")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", base), fmt.Sprintf("A%d", base), bold)
	for c, h := range []string{"首位数字", "观测占比", "理论占比", "样本条数"} {
		axis, _ := excelize.CoordinatesToCellName(c+1, base+1)
		_ = f.SetCellValue(sheet, axis, h)
		_ = f.SetCellStyle(sheet, axis, axis, bold)
	}
	for i, d := range a.Integrity.Benford {
		vals := []interface{}{d.Digit, pct(d.Observed), pct(d.Expected), d.Count}
		for c, v := range vals {
			axis, _ := excelize.CoordinatesToCellName(c+1, base+2+i)
			_ = f.SetCellValue(sheet, axis, v)
		}
	}

	_ = f.SetCellValue(sheet, "J1", fmt.Sprintf("【总体结论】%s\n\n%s",
		integrityVerdict(a.Integrity.Overall), a.Integrity.Disclaimer))
}

// writeTalent renders sheet 九: the 育人成效与团队效能 page.
//
// Layout choice worth explaining: the roster keeps its original order and the
// "投入证据" column is prose, not a score. An Excel sheet with a numeric
// contribution column *will* get sorted descending by whoever opens it, and
// at that moment an honest evidence table silently becomes a ranking that
// nobody on the team agreed to publish.
func (s *EvidenceService) writeTalent(f *excelize.File, sheet string, t *TalentReport) {
	if t == nil {
		return
	}
	rows := make([][]interface{}, 0, len(t.Roster))
	for _, m := range t.Roster {
		role := m.ProjectRole
		if m.IsAdvisor {
			role += "（指导教师）"
		}
		rows = append(rows, []interface{}{
			m.Name, role, m.College, m.Major, m.Grade,
			m.AdminOps, m.RecyclingOrders, m.ActiveDays, m.SpanDays,
			m.FirstSeen, m.LastSeen, m.Evidence, m.Note,
		})
	}
	s.writeTable(f, sheet,
		[]string{
			"姓名", "项目分工", "学院", "专业", "年级",
			"管理端操作数", "回收记录数", "活跃天数", "参与跨度(天)",
			"首次活动", "末次活动", "平台可核验的投入证据", "团队声明的线下投入",
		},
		rows)

	base := len(rows) + 3
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})

	put := func(row int, label, value string) int {
		axis := fmt.Sprintf("A%d", row)
		_ = f.SetCellValue(sheet, axis, label)
		_ = f.SetCellStyle(sheet, axis, axis, bold)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), value)
		return row + 1
	}

	r := put(base, "团队结构", fmt.Sprintf(
		"共 %d 人（学生 %d、指导教师 %d）；覆盖 %d 个学院、%d 个专业；分工覆盖：%s",
		t.Structure.TotalMembers, t.Structure.Students, t.Structure.Advisors,
		countRegistered(t.Structure.Colleges), countRegistered(t.Structure.Majors),
		strings.Join(t.Structure.RoleCoverage, "、"),
	))
	if t.Structure.UnregisteredCollege > 0 || t.Structure.UnregisteredMajor > 0 {
		r = put(r, "花名册完整度", fmt.Sprintf(
			"学院未登记 %d 人、专业未登记 %d 人 —— 这是提交前最容易补齐、也最影响下方指数的一项。",
			t.Structure.UnregisteredCollege, t.Structure.UnregisteredMajor))
	}
	for _, d := range t.Diversity {
		value := "无法判定"
		if d.Level == "OK" {
			value = fmt.Sprintf("%.4f", d.Value)
		}
		r = put(r, d.Dimension+"交叉度", fmt.Sprintf("%s — %s", value, d.Interpretation))
	}
	r = put(r, "育人覆盖面", fmt.Sprintf(
		"统计窗口内平台新增用户 %d 人，实际参与回收 %d 人 / %d 单；核心团队学生 %d 人。",
		t.Engagement.NewPlatformUsers, t.Engagement.ParticipatingUsers,
		t.Engagement.ParticipationOrders, t.Engagement.CoreStudents))
	r = put(r, "可观测性", fmt.Sprintf(
		"%d 名成员在窗口内有平台可核验记录，%d 名成员无平台记录（未关联账号或全部投入发生在线下）。",
		t.Engagement.ObservedMembers, t.Engagement.SilentMembers))

	_ = f.SetCellValue(sheet, "O1", "【口径声明】\n· "+strings.Join(t.Notes, "\n· "))
	_ = f.SetCellValue(sheet, "O3", "【本页不能证明什么】\n· "+strings.Join(t.Caveats, "\n· "))
	_ = f.SetCellStyle(sheet, "O1", "O1", bold)
	_ = f.SetCellStyle(sheet, "O3", "O3", bold)
}

// countRegistered counts buckets excluding the「未登记」residual, so a roster
// with three blanks does not claim to span four colleges.
func countRegistered(buckets []CategoryCount) int {
	n := 0
	for _, b := range buckets {
		if b.Name != unregisteredLabel {
			n++
		}
	}
	return n
}

// talentMarkdown writes the companion note for sheet 九.
func talentMarkdown(t *TalentReport) string {
	var b strings.Builder
	b.WriteString("# 育人成效与团队效能说明\n\n")
	b.WriteString(fmt.Sprintf("统计窗口：%s ~ %s　生成时间：%s\n\n", t.Start, t.End, t.GeneratedAt))

	b.WriteString("## 一、这页解决什么问题\n\n")
	b.WriteString("评审细则里「个人成长/教育维度」与「团队维度」合计接近总分一半，其中一条是**「团队与项目关系的真实性、紧密性；成员对项目的各项投入情况」**。\n")
	b.WriteString("这条题目 PPT 天然答不好——成员名单可以写，投入没法自证。本页从平台的操作流水里取证：\n\n")
	b.WriteString("- 管理端操作来自 `audit_logs`（自 R14 起逐条记录 actor / action / 时间 / TraceID）；\n")
	b.WriteString("- C 端参与来自 `recycling_orders`；\n")
	b.WriteString("- 两条流水按 UTC+8 自然日**取并集**去重后得到活跃天数。\n\n")

	b.WriteString("## 二、必须先说清楚的边界\n\n")
	for _, c := range t.Caveats {
		b.WriteString("- " + c + "\n")
	}
	b.WriteString("\n> 这段不是免责声明模板，是这页数据的使用条件。把「无记录」讲成「没干活」，")
	b.WriteString("在答辩现场会被负责线下调研的同学当场否掉，比不交这页更糟。\n\n")

	b.WriteString("## 三、核算口径\n\n")
	for _, n := range t.Notes {
		b.WriteString("- " + n + "\n")
	}

	b.WriteString("\n## 四、团队结构\n\n")
	b.WriteString(fmt.Sprintf("| 项 | 值 |\n| --- | --- |\n"))
	b.WriteString(fmt.Sprintf("| 成员总数 | %d |\n", t.Structure.TotalMembers))
	b.WriteString(fmt.Sprintf("| 学生 / 指导教师 | %d / %d |\n", t.Structure.Students, t.Structure.Advisors))
	b.WriteString(fmt.Sprintf("| 覆盖学院数 | %d |\n", countRegistered(t.Structure.Colleges)))
	b.WriteString(fmt.Sprintf("| 覆盖专业数 | %d |\n", countRegistered(t.Structure.Majors)))
	b.WriteString(fmt.Sprintf("| 分工覆盖 | %s |\n", strings.Join(t.Structure.RoleCoverage, "、")))
	if t.Structure.UnregisteredCollege > 0 || t.Structure.UnregisteredMajor > 0 {
		b.WriteString(fmt.Sprintf("| ⚠ 未登记 | 学院 %d 人 / 专业 %d 人 |\n",
			t.Structure.UnregisteredCollege, t.Structure.UnregisteredMajor))
	}

	b.WriteString("\n## 五、跨学科交叉度\n\n")
	for _, d := range t.Diversity {
		b.WriteString(fmt.Sprintf("### %s\n\n", d.Dimension))
		if d.Level == "OK" {
			b.WriteString(fmt.Sprintf("**%.4f**（样本 %d 人 / %d 类）\n\n", d.Value, d.SampleSize, d.Categories))
		} else {
			b.WriteString("**无法判定**\n\n")
		}
		b.WriteString(d.Interpretation + "\n\n")
		b.WriteString("> 方法：" + d.Method + "\n\n")
	}

	b.WriteString("## 六、育人覆盖面\n\n")
	b.WriteString(fmt.Sprintf("- 窗口内平台新增用户：**%d** 人\n", t.Engagement.NewPlatformUsers))
	b.WriteString(fmt.Sprintf("- 窗口内实际参与回收：**%d** 人 / **%d** 单\n",
		t.Engagement.ParticipatingUsers, t.Engagement.ParticipationOrders))
	b.WriteString(fmt.Sprintf("- 核心团队：学生 **%d** 人、指导教师 **%d** 人\n",
		t.Engagement.CoreStudents, t.Engagement.CoreAdvisors))
	b.WriteString(fmt.Sprintf("- 平台可观测成员 **%d** 人 / 无平台记录 **%d** 人\n",
		t.Engagement.ObservedMembers, t.Engagement.SilentMembers))

	b.WriteString("\n## 七、怎么用这页\n\n")
	b.WriteString("1. **先补花名册**。未登记的学院/专业会直接压低交叉度，而这是提交前十分钟就能修好的。\n")
	b.WriteString("2. **给无记录的成员补线下佐证**。调研照片、访谈记录、宣讲签到表——填进花名册的「线下投入」字段，会原样进入本页。\n")
	b.WriteString("3. **不要为了好看去刷操作**。活跃天数与跨度是并列呈现的，突击刷出来的记录会表现为「跨度极短、活跃天数集中」，比原始数据更可疑。\n")
	b.WriteString("4. **答辩时直接引用**。被问到某位成员做了什么，本页给的是可回溯到 TraceID 的操作流水，而不是形容词。\n")
	return b.String()
}

// writeIP renders sheet 十: the 知识产权佐证合规台账.
//
// The column order is deliberate. 「结论」 sits immediately after the title, so
// the first thing anyone reads is whether the row may be submitted — not the
// impressive-looking certificate number. Teams skim their own exports; putting
// the verdict last would guarantee it gets skipped by exactly the person who
// needs it.
//
// There is no count row anywhere on this sheet other than the per-stage tally,
// for the reason spelled out on IPService: a merged 「合计」 is the standard
// inflation move for 创新维度.
func (s *EvidenceService) writeIP(f *excelize.File, sheet string, l *IPLedger) {
	if l == nil {
		return
	}
	rows := make([][]interface{}, 0, len(l.Records))
	for _, r := range l.Records {
		names := make([]string, 0, len(r.Signatories))
		for _, sig := range r.Signatories {
			tag := "学生"
			if !sig.IsStudent {
				tag = "非学生"
			}
			if sig.Source == "DECLARED" {
				tag += "·自填"
			}
			names = append(names, fmt.Sprintf("%d.%s(%s)", sig.Ordinal, sig.Name, tag))
		}
		issues := make([]string, 0, len(r.Findings))
		for _, fd := range r.Findings {
			issues = append(issues, fmt.Sprintf("[%s %s] %s", fd.Level, fd.Code, fd.Message))
		}
		rows = append(rows, []interface{}{
			r.Title, r.Verdict, r.KindLabel, r.StageLabel,
			r.ApplicationNo, r.CertificateNo,
			formatDatePtr(r.FiledAt), formatDatePtr(r.GrantedAt),
			r.Applicant, strings.Join(names, "；"),
			r.RelatedModule, r.VerifyChannel, r.VerifyKey,
			strings.Join(issues, "\n"), r.Note,
		})
	}
	s.writeTable(f, sheet,
		[]string{
			"成果名称", "结论", "类型", "状态",
			"申请号/受理号", "证书号/登记号", "申请日", "授权日",
			"申请人/权利人", "署名顺序", "对应系统模块",
			"官方可核验渠道", "核验用编号", "校验发现", "备注",
		},
		rows)

	base := len(rows) + 3
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	put := func(row int, label, value string) int {
		axis := fmt.Sprintf("A%d", row)
		_ = f.SetCellValue(sheet, axis, label)
		_ = f.SetCellStyle(sheet, axis, axis, bold)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), value)
		return row + 1
	}

	r := put(base, "分状态计数", fmt.Sprintf(
		"已授权 %d 项、已受理未授权 %d 项、已提交未受理 %d 项、撰写中 %d 项、已驳回或撤回 %d 项",
		l.Tally.Granted, l.Tally.Accepted, l.Tally.Filed, l.Tally.Drafting, l.Tally.Closed))
	r = put(r, "可作为佐证提交", fmt.Sprintf(
		"%d 项（其中 %d 项材料不齐待补件）；%d 项存在阻断项暂不可提交",
		l.Tally.Citable, l.Tally.MissingDo, l.Tally.Blocked))
	r = put(r, "申报书可直接引用表述", l.DeclarableStatement)
	if len(l.ActionItems) > 0 {
		r = put(r, "提交前待办", strings.Join(l.ActionItems, "\n"))
	}
	_ = r

	_ = f.SetCellValue(sheet, "Q1", "【口径声明】\n· "+strings.Join(l.Notes, "\n· "))
	_ = f.SetCellValue(sheet, "Q3", "【校验依据】\n· "+strings.Join(l.RuleRefs, "\n· "))
	_ = f.SetCellValue(sheet, "Q5", "【本页不能证明什么】\n· "+strings.Join(l.Caveats, "\n· "))
	for _, axis := range []string{"Q1", "Q3", "Q5"} {
		_ = f.SetCellStyle(sheet, axis, axis, bold)
	}
}

// formatDatePtr renders an optional date, leaving unknown dates visibly blank
// rather than printing a zero-value 0001-01-01 that looks like real data.
func formatDatePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// ipMarkdown writes the companion note for sheet 十.
func ipMarkdown(l *IPLedger) string {
	var b strings.Builder
	b.WriteString("# 知识产权佐证说明\n\n")
	b.WriteString(fmt.Sprintf("生成时间：%s\n\n", l.GeneratedAt.Format("2006-01-02 15:04:05")))

	b.WriteString("## 一、这页解决什么问题\n\n")
	b.WriteString("创新维度占评审权重 20%–30%，专利/软著是其中最硬的一类佐证。但资格及形式审查对材料有明确要求，")
	b.WriteString("不满足的成果不但不加分，还可能触发资格质疑——按竞赛章程，经核实的作假会从学校团体总分中扣除相当于一等奖分值的双倍分数。\n\n")
	b.WriteString("本页把这些要求变成逐条机器校验，在提交前把问题暴露出来，而不是等评委来发现。\n\n")

	b.WriteString("## 二、校验依据\n\n")
	for _, ref := range l.RuleRefs {
		b.WriteString("- " + ref + "\n")
	}
	b.WriteString("\n关键条款：**已授权须提供正式证书；已受理未授权须提供受理通知书 + 校内审查材料或代理机构证明；")
	b.WriteString("专利/论文署名须为第一作者（指导教师可列第二作者或通讯作者）；已转让的专利作品不得参赛。**\n\n")

	b.WriteString("## 三、当前台账状态\n\n")
	b.WriteString(fmt.Sprintf("- 已授权 %d 项、已受理未授权 %d 项、已提交未受理 %d 项、撰写中 %d 项、已驳回或撤回 %d 项\n",
		l.Tally.Granted, l.Tally.Accepted, l.Tally.Filed, l.Tally.Drafting, l.Tally.Closed))
	b.WriteString(fmt.Sprintf("- 可作为佐证提交 **%d 项**；其中材料不齐待补件 %d 项\n", l.Tally.Citable, l.Tally.MissingDo))
	b.WriteString(fmt.Sprintf("- 存在阻断项、暂不可提交 %d 项\n\n", l.Tally.Blocked))
	b.WriteString("**申报书可直接引用的表述：**\n\n> " + l.DeclarableStatement + "\n\n")

	if len(l.ActionItems) > 0 {
		b.WriteString("## 四、提交前待办清单\n\n")
		for _, a := range l.ActionItems {
			b.WriteString("- [ ] " + a + "\n")
		}
		b.WriteString("\n")
	} else {
		b.WriteString("## 四、提交前待办清单\n\n当前无待办项。\n\n")
	}

	b.WriteString("## 五、为什么不给「知识产权合计 N 项」\n\n")
	b.WriteString("把已授权与已受理合并成一个数字，是创新维度最常见的注水手法：写在 PPT 上很好看，")
	b.WriteString("评委一句「这 N 项里几项拿到证书了」就会当场塌掉。本页因此不提供该口径——")
	b.WriteString("不是遗漏，是刻意不做。分状态陈述反而更可信：**已授权 X 项 + 在审 Y 项**，说明团队既有成果也在持续投入。\n\n")

	b.WriteString("## 六、本页不能证明什么\n\n")
	for _, c := range l.Caveats {
		b.WriteString("- " + c + "\n")
	}
	return b.String()
}

// writeExternalEvidence renders sheet 十一（外部佐证核对）.
//
// Column order puts 材料数字 immediately next to 平台同口径数值 and then the
// 偏差 — the three cells a judge's eye travels across in one motion. Burying
// the platform figure ten columns away from the claim would make the sheet
// technically complete and practically useless, which is the failure mode
// every reconciliation report falls into.
func (s *EvidenceService) writeExternalEvidence(f *excelize.File, sheet string, l *ExternalEvidenceLedger) {
	if l == nil {
		return
	}
	rows := make([][]interface{}, 0, len(l.Records))
	for _, r := range l.Records {
		issues := make([]string, 0, len(r.Findings))
		for _, fd := range r.Findings {
			issues = append(issues, fmt.Sprintf("[%s %s] %s", fd.Level, fd.Code, fd.Message))
		}
		// A delta only means something when both sides of the comparison
		// exist. Printing "0.0%" for a qualitative 媒体报道 would invent an
		// agreement that was never tested.
		delta := "—"
		switch r.Outcome {
		case ReconMatch, ReconOverstated, ReconUnderstated:
			delta = fmt.Sprintf("%+.1f%%", r.DeltaPct*100)
		}
		claim := r.ClaimDisplay
		if claim == "" {
			claim = "（无数字声称）"
		}
		platform := r.PlatformDisplay
		if platform == "" {
			platform = "—"
		}
		computed := ""
		if !r.ComputedAt.IsZero() {
			computed = r.ComputedAt.Format("2006-01-02 15:04:05")
		}
		rows = append(rows, []interface{}{
			r.Title, r.Verdict, r.KindLabel, r.Issuer, r.IssuedAt,
			r.ClaimMetricLabel, claim, platform, delta, r.OutcomeLabel,
			r.ScopeLabel, r.Formula, r.CrossRef, computed,
			r.Attachment, r.PublicURL,
			strings.Join(issues, "\n"), r.Note,
		})
	}
	s.writeTable(f, sheet,
		[]string{
			"材料名称", "结论", "类型", "出具单位", "出具日期",
			"声称指标", "材料数字", "平台同口径数值", "偏差", "核对结论",
			"核对范围", "计算口径", "交叉参照", "核对时间",
			"附件", "公开链接", "校验发现", "备注",
		},
		rows)

	base := len(rows) + 3
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	put := func(row int, label, value string) int {
		axis := fmt.Sprintf("A%d", row)
		_ = f.SetCellValue(sheet, axis, label)
		_ = f.SetCellStyle(sheet, axis, axis, bold)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), value)
		return row + 1
	}

	r := put(base, "分结论计数", fmt.Sprintf(
		"一致 %d 件、材料数字高于平台 %d 件、材料数字低于平台 %d 件、无法核对 %d 件、定性佐证 %d 件",
		l.Tally.Matched, l.Tally.Overstated, l.Tally.Understated,
		l.Tally.Unverifiable, l.Tally.Qualitative))
	r = put(r, "提交风险", fmt.Sprintf(
		"存在阻断项 %d 件；涉密不随包分发 %d 件",
		l.Tally.Blocked, l.Tally.Confidential))
	r = put(r, "申报书可直接引用表述", l.DeclarableStatement)
	if len(l.ActionItems) > 0 {
		r = put(r, "提交前待办", strings.Join(l.ActionItems, "\n"))
	}
	_ = r

	_ = f.SetCellValue(sheet, "T1", "【口径声明】\n· "+strings.Join(l.Notes, "\n· "))
	_ = f.SetCellValue(sheet, "T3", "【核对依据】\n· "+strings.Join(l.RuleRefs, "\n· "))
	_ = f.SetCellValue(sheet, "T5", "【本页不能证明什么】\n· "+strings.Join(l.Caveats, "\n· "))
	for _, axis := range []string{"T1", "T3", "T5"} {
		_ = f.SetCellStyle(sheet, axis, axis, bold)
	}
}

// externalEvidenceMarkdown writes the companion note for sheet 十一.
func externalEvidenceMarkdown(l *ExternalEvidenceLedger) string {
	var b strings.Builder
	b.WriteString("# 外部佐证核对说明\n\n")
	b.WriteString(fmt.Sprintf("生成时间：%s\n\n", l.GeneratedAt.Format("2006-01-02 15:04:05")))

	b.WriteString("## 一、这页解决什么问题\n\n")
	b.WriteString("试点报告、合作单位盖章证明、媒体报道是平台自己生不出来的佐证，也是「实效性」维度最有分量的材料。")
	b.WriteString("但它们同时是风险最高的材料：一份写着 5 吨的盖章证明，配上一份导出 3.2 吨的数据包，")
	b.WriteString("在评审眼里不是四舍五入，是章程第二十五条所称的伪造证明材料。\n\n")
	b.WriteString("本页不做文件柜（Paperless-ngx 这类开源文档系统已经做得比我们好得多），只回答一个它们回答不了的问题：\n\n")
	b.WriteString("> 这份材料上印着的数字，和平台按同一口径重算出来的数字，对得上吗？\n\n")

	b.WriteString("## 二、核对依据\n\n")
	for _, ref := range l.RuleRefs {
		b.WriteString("- " + ref + "\n")
	}
	b.WriteString("\n**第二十六条尤其关键：质疑投诉期在获奖之后才开启，为期 30 天。**")
	b.WriteString("届时平台数字早就随着回收继续增长而变化，团队若拿不出当初的数值、口径与核对时间，")
	b.WriteString("「数字变了是因为我们还在回收」这句解释是说不完的。因此每条核对都留了快照。\n\n")

	b.WriteString("## 三、当前核对结果\n\n")
	b.WriteString(fmt.Sprintf("- 一致 %d 件、材料数字低于平台（保守）%d 件、定性佐证 %d 件\n",
		l.Tally.Matched, l.Tally.Understated, l.Tally.Qualitative))
	b.WriteString(fmt.Sprintf("- 材料数字高于平台 **%d 件**、平台无法核对 %d 件\n",
		l.Tally.Overstated, l.Tally.Unverifiable))
	b.WriteString(fmt.Sprintf("- 存在阻断项、提交前须处理 %d 件；涉密不随包分发 %d 件\n\n",
		l.Tally.Blocked, l.Tally.Confidential))
	b.WriteString("**申报书可直接引用的表述：**\n\n> " + l.DeclarableStatement + "\n\n")

	if len(l.ByKind) > 0 {
		b.WriteString("### 材料构成\n\n| 类型 | 件数 |\n| --- | --- |\n")
		for _, k := range l.ByKind {
			b.WriteString(fmt.Sprintf("| %s | %d |\n", k.Label, k.Count))
		}
		b.WriteString("\n")
	}

	if len(l.ActionItems) > 0 {
		b.WriteString("## 四、提交前待办清单\n\n")
		for _, a := range l.ActionItems {
			b.WriteString("- [ ] " + a + "\n")
		}
		b.WriteString("\n")
	} else {
		b.WriteString("## 四、提交前待办清单\n\n当前无待办项。\n\n")
	}

	b.WriteString("## 五、为什么高报和低报要分开数\n\n")
	b.WriteString("绝大多数核对报告会给一个「偏差 N 件」。这个口径正好抹掉了唯一有用的信号：")
	b.WriteString("低报是保守，答辩时说一句「以平台核证数据为准」就过去了；")
	b.WriteString("高报是章程第二十五条点名的行为，一旦被质疑核实，取消奖励并重算学校团体总分。")
	b.WriteString("两者绝不是同一个数字，本页因此不提供合并偏差口径。\n\n")
	b.WriteString("同理，「无法核对」也没有并入「通过」。它是独立结论——")
	b.WriteString("最容易在答辩现场炸掉的，恰恰是那些没人核过的数字。\n\n")

	b.WriteString("## 六、本页不能证明什么\n\n")
	for _, c := range l.Caveats {
		b.WriteString("- " + c + "\n")
	}
	return b.String()
}

// integrityVerdict turns a machine level into a sentence a team can act on.
func integrityVerdict(level string) string {
	switch level {
	case "WARN":
		return "存在需要处理的项：请先按“解读与建议”逐条核对或准备说明，再提交材料。"
	case "NOTICE":
		return "存在轻微提示项：建议在申报书数据说明中主动交代成因，避免评委自行揣测。"
	case "INCONCLUSIVE":
		return "部分检查因样本量不足无法判定：这是如实标注，不是隐藏问题。随着数据积累会自动转为可判定。"
	default:
		return "未发现会引起评审质疑的数据形态。"
	}
}

// applicationMarkdown writes the human-facing filling guide shipped in the ZIP.
func applicationMarkdown(a *ApplicationSheet) string {
	var b strings.Builder
	b.WriteString("# 塑链 · 申报书数据页填写指引\n\n")
	b.WriteString(fmt.Sprintf("- 赛事：%s\n- 统计周期：%s ~ %s\n- 生成时间：%s\n\n",
		a.Contest, a.Start, a.End, a.GeneratedAt))

	b.WriteString("## 一、为什么需要这一页\n\n")
	b.WriteString("参赛队通常从看板上手抄数字进申报书，于是出现三类致命问题：\n\n")
	b.WriteString("1. **口径漂移**——申报书和佐证材料包的数字对不上。评委必然交叉核对，对不上即被视为数据造假。\n")
	b.WriteString("2. **无法回溯**——被问“这个数怎么算出来的”，现场答不上来。\n")
	b.WriteString("3. **人造痕迹**——数字被“整理”成整数、等差或恒定增长率，这是评审培训材料明确点名的红色信号。\n\n")
	b.WriteString("本页把三件事一次性解决：每个数字自带取数来源与计算公式；所有数字与佐证材料包同一次快照生成；\n")
	b.WriteString("并附一份数据可信度体检，在评委开口之前先自查。\n\n")

	b.WriteString("## 二、可直接填报的指标\n\n")
	b.WriteString("| 指标 | 填报值 | 取数来源 | 计算口径 | 跨页对账 |\n|---|---|---|---|---|\n")
	for _, m := range a.Metrics {
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s |\n",
			m.Label, m.Display, m.Source, m.Formula, m.CrossRef))
	}

	b.WriteString("\n## 三、月度趋势\n\n")
	b.WriteString("| 月份 | 订单数 | 核证订单数 | 核证重量(kg) | 核证减碳(kg) | 新增用户 |\n|---|---|---|---|---|---|\n")
	for _, m := range a.Monthly {
		b.WriteString(fmt.Sprintf("| %s | %d | %d | %.2f | %.2f | %d |\n",
			m.Month, m.Orders, m.Verified, m.WeightKg, m.CarbonKg, m.NewUsers))
	}
	b.WriteString("\n> 无业务的月份如实显示为 0。删掉空月会让断续的试点看起来像平滑增长，" +
		"这正是评审最反感的修饰。\n\n")

	b.WriteString("## 四、项目简介数据草稿\n\n")
	b.WriteString(a.Narrative)
	b.WriteString("\n\n## 五、数据可信度体检\n\n")
	b.WriteString(fmt.Sprintf("**总体结论：%s** — %s\n\n", a.Integrity.Overall, integrityVerdict(a.Integrity.Overall)))
	b.WriteString("| 检查项 | 结论 | 统计量 | 样本量 | 说明 |\n|---|---|---|---|---|\n")
	for _, fd := range a.Integrity.Findings {
		b.WriteString(fmt.Sprintf("| %s | %s | %s=%.4f | %d | %s |\n",
			fd.Name, fd.Level, fd.StatisticName, fd.Statistic, fd.SampleSize, fd.Summary))
	}
	b.WriteString("\n" + a.Integrity.Disclaimer + "\n\n")

	b.WriteString("## 六、口径声明（建议原样附在申报书数据说明中）\n\n")
	for _, n := range a.Notes {
		b.WriteString("- " + n + "\n")
	}
	return b.String()
}

func coverageMarkdown(m *CoverageMatrix) string {
	sum := m.Summary
	var b strings.Builder
	b.WriteString("# 塑链 · 区域覆盖与下沉实效说明\n\n")
	b.WriteString(fmt.Sprintf("- 统计周期：%s ~ %s\n", sum.Start, sum.End))
	b.WriteString(fmt.Sprintf("- 回收点总数：**%d**，覆盖省级行政区 **%d** 个，地级行政区 **%d** 个\n",
		sum.TotalPoints, sum.ProvinceCount, sum.CityCount))
	b.WriteString(fmt.Sprintf("- 下沉县域及以下点位：**%d**（占比 %s），其中乡镇 %d、县域 %d\n",
		sum.SinkingPoints, pct(sum.SinkingRate), sum.TownshipPoints, sum.CountyPoints))
	b.WriteString(fmt.Sprintf("- 场景分布：校园 %d、社区 %d\n", sum.CampusPoints, sum.CommunityPoints))
	b.WriteString(fmt.Sprintf("- 行政区划识别率：**%s**（未识别 %d 个点位）\n\n", pct(sum.RecognitionRate), sum.UnresolvedPoints))

	b.WriteString("## 该指标回答的评审问题\n\n")
	b.WriteString("红旅赛道“实效性”维度要求项目证明服务**真实下沉**到社区、校园与乡镇，而非集中在少数城市刷数据。\n")
	b.WriteString("本页把每一个回收点还原为「省 → 市 → 场景 → 城乡层级」四个可聚合维度，逐点可核查。\n\n")

	b.WriteString("## 数据口径与已知局限（如实披露）\n\n")
	b.WriteString("1. 行政区划以回收点的结构化字段为单一真源；历史存量点位仅有自由文本地址时，由内置解析器兜底。\n")
	b.WriteString("2. 解析器只认行政区划通名（省/自治区/市/自治州/地区/盟/区/县/旗），**不猜**：\n")
	b.WriteString("   无省级前缀且无法定位的地址一律计入“未识别”并计入识别率分母。\n")
	b.WriteString("3. 场景分类基于通名关键词（大学/学院/中学/社区/小区/产业园/商场…），\n")
	b.WriteString("   不识别高校口语简称（如“浙大”），此类点位会落入“其他”，建议由运营补全结构化字段。\n")
	b.WriteString("4. “参与人次”为各点位内部去重后求和，跨点位不去重；平台级去重人数见数据包第一页。\n")
	return b.String()
}

func (s *EvidenceService) writeChecklist(f *excelize.File, sheet, contest string) {
	headers := []string{"评审维度", "所需佐证材料", "系统提供情况", "状态"}
	rows := [][]interface{}{
		{"教育维度(30分)", "专创融合/育人成效说明、团队成长记录", "育人成效需团队在教育维度文档中补充", "需团队补充"},
		{"创新维度(20-30分)", "技术/模式创新成果、专利/软著", "AI材质识别+YOLOv8、链上存证、数字孪生(本数据包含技术基线)", "部分可导出"},
		{"团队维度(15-20分)", "多学科团队介绍、分工、外部资源", "团队架构需团队在申报书中补充", "需团队补充"},
		{"商业维度(15-30分)", "商业模式、经营数据、客户/用户", "回收订单/用户/积分数据可由本包导出", "部分可导出"},
		{"社会价值维度(10分)", "带动就业、生态文明、民生福祉", "减碳量/回收量/SDG映射见第三页", "可导出"},
		{"红旅·公益性", "社会价值导向、公益成果", "减碳与社区回收点覆盖可佐证", "可导出"},
		{"红旅·实效性", "乡村振兴/社区治理贡献", "第六页区域覆盖矩阵：省/市广度 + 校园·社区·乡镇下沉度，逐点可核查", "可导出"},
		{"红旅·可持续性", "自我造血/长期运营能力", "碳积分激励闭环、运营模式可阐述", "需团队补充"},
		{"项目申报书", "官方申报表", "由团队按赛事模板填写", "需团队补充"},
		{"商业计划书", "BP(背景/市场/模式/财务/团队)", "数据可由本包支撑", "需团队补充"},
		{"路演PPT", "≤20页 PDF", "由团队制作(数据引用本包)", "需团队补充"},
		{"展示视频", "MP4 ≤1分30秒 H.264/AAC", "由团队拍摄(数据引用本包)", "需团队补充"},
		{"知识产权证明", "软著/专利证书", "建议申报项见第四页(证书待取得)", "待申报"},
		{"合作协议", "校企/政府/回收企业协议", "需团队归集扫描件", "需团队补充"},
		{"试点/用户证明", "试点报告、用户感谢信、媒体", "订单与存证为客观试点证据", "部分可导出"},
		{"财务/减碳数据", "营收、减碳核算", "见第一、三页(系统导出)", "可导出"},
	}
	s.writeTable(f, sheet, headers, rows)
}

// ---- text helpers ----

func writeZipFile(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func methodologyMarkdown(contest string, start, end time.Time, carbonKg float64) string {
	var b strings.Builder
	b.WriteString("# 塑链 · 碳减排方法学说明\n\n")
	b.WriteString(fmt.Sprintf("- 适用赛事：%s\n", contest))
	b.WriteString(fmt.Sprintf("- 统计周期：%s ~ %s\n", start.Format("2006-01-02"), end.Format("2006-01-02")))
	b.WriteString("\n## 核算方法\n")
	b.WriteString("本平台采用**简化排放因子法**核算回收行为带来的碳减排量，核心公式为：\n\n")
	b.WriteString("```\n碳减排量(kgCO2e) = 回收重量(kg) × 材质回收减排因子\n                 + 运输排放差额 − 再加工能耗排放\n```\n\n")
	b.WriteString("各材质因子、数据来源与边界均通过 `GET /carbon/methodology` 公开披露，因子来源于公开 LCA 数据库并标注版本与来源 URL，确保可追溯、可复核。\n\n")
	b.WriteString("## 重要声明\n")
	b.WriteString("本核算为**简化方法**，非完整生命周期评价(LCA)，所得数值**不等同于 CCER 等可交易碳资产**，仅用于项目社会效益展示与赛事佐证。\n\n")
	b.WriteString(fmt.Sprintf("## 周期内核证减碳量\n周期内核证减碳量合计 **%.2f kgCO2e**，等价于为应对气候变化作出的可量化贡献。\n", carbonKg))
	return b.String()
}

func checklistMarkdown(contest string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# 塑链 · 赛事佐证材料清单（%s）\n\n", contest))
	b.WriteString("本清单将评审维度与所需佐证材料一一对应，便于团队逐项准备、查漏补缺。\n\n")
	b.WriteString("| 评审维度 | 所需佐证 | 系统提供情况 | 状态 |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	lines := []string{
		"教育维度|专创融合/育人成效说明|团队补充|需团队补充",
		"创新维度|技术/模式创新成果、专利软著|AI识别+链上存证+数字孪生(技术基线)|部分可导出",
		"团队维度|多学科团队、分工、外部资源|申报书补充|需团队补充",
		"商业维度|商业模式、经营数据|订单/用户/积分可导出|部分可导出",
		"社会价值维度|带动就业、生态文明|减碳量/SDG映射|可导出",
		"红旅·公益性|社会价值导向|减碳与社区回收|可导出",
		"红旅·实效性|乡村振兴/社区治理|数据包第六页区域覆盖矩阵(省市广度+乡镇下沉度)|可导出",
		"红旅·可持续性|自我造血能力|碳积分闭环|需团队补充",
		"申报书|官方申报表|团队填写|需团队补充",
		"商业计划书|BP|数据可支撑|需团队补充",
		"路演PPT|≤20页PDF|数据引用本包|需团队补充",
		"展示视频|MP4≤1分30秒|数据引用本包|需团队补充",
		"知识产权|软著/专利|建议申报项见数据包|待申报",
		"合作协议|校企/政企协议|团队归集|需团队补充",
		"试点/用户证明|试点报告/感谢信/媒体|订单与存证为客观证据|部分可导出",
		"财务/减碳数据|营收、减碳核算|数据包第一、三页|可导出",
	}
	for _, l := range lines {
		b.WriteString("| " + strings.ReplaceAll(l, "|", " | ") + " |\n")
	}
	b.WriteString("\n> 说明：标注“可导出/部分可导出”的条目已由 `GET /api/v1/admin/competition/evidence-package` 自动生成于 `赛事举证数据包.xlsx`；标注“需团队补充”的条目为叙述性材料，应由团队结合真实调研、合作协议、媒体报道等另行归集。\n")
	return b.String()
}
