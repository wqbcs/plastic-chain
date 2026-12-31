package service

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
)

// ===== S11-① 生产者认证独立印章链：对抗性测试 =====
//
// 与 S10 carbon 链同一套威胁模型，只是凭证可变（每组织一条、原地重认证）。
// 三道控制各有盲区，测试按盲区组织：
//
//	改法                               contents_match  seals_valid
//	删除整行 / 换序（seq 缺口）            ✓              ✓          ← VerifyOrgChain 的 seq 连续性抓到
//	只改字段、不动摘要                     ✓ 抓到           ✓
//	改字段并重算摘要（无密钥攻击者）          ✓             ✗ 抓到        ← 这是 S11-① 存在的理由
//
// 最后一行：老实现只有 payload_hash，第三种改法完全无感——和 S10 修 CertRecord
// 之前一模一样。一个 S10 之前就存在的对抗性测试，正好抓住"篡改 carbon_kg 但印章仍
// 过"的盲区；这里用生产者证书再印证一次：重算摘要的攻击者逃不过带密钥印章。

func boolPtr(b bool) *bool { return &b }

func certifyOrg(t *testing.T, svc OrganizationCertService, orgID uint64) {
	t.Helper()
	issued := time.Now().Add(-time.Hour).In(period.BusinessZone)
	expires := time.Now().Add(24 * 365 * time.Hour).In(period.BusinessZone)
	require.NoError(t, svc.UpdateCert(orgID, 1, OrgCertUpdateFields{
		Certified:     boolPtr(true),
		CertType:      "PROCESSING_LICENSE",
		CertNo:        "L-" + strconv.FormatUint(orgID, 10),
		CertIssuedAt:  &issued,
		CertExpiresAt: &expires,
	}))
}

func latestProducer(t *testing.T, db *gorm.DB, orgID uint64) *model.CertRecord {
	t.Helper()
	rec, err := repository.NewCertRecordRepository(db).LatestBySubject(model.CertSubjectProducer, orgID)
	require.NoError(t, err)
	require.NotNil(t, rec, "生产者 CertRecord 应已存在")
	return rec
}

// 1. 首次签发即带密钥印章，链首 prev_seal = 显式 GENESIS。
func TestProducerCertSealedOnCertify(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	orgID := seedCertifiableOrg(t, db)
	certifyOrg(t, svc, orgID)

	rec := latestProducer(t, db, orgID)
	require.NotNil(t, rec.ProducerChainSeq)
	require.Equal(t, uint64(1), *rec.ProducerChainSeq, "第一条从 1 开始")
	require.Equal(t, certseal.AlgoHMACChainV1, rec.SealAlgo)
	require.Len(t, rec.IntegritySeal, 64, "HMAC-SHA256 hex = 64 chars")
	require.Equal(t, certseal.GenesisSeal, rec.PrevSeal,
		"链首必须是显式 GENESIS 而不是空串——空串会让'抹掉 prev_seal'伪装成新链起点")
}

// 2. 多条生产者证书形成连续的独立链，每条接上前一条印章。
func TestProducerCertsFormContiguousChain(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	ids := []uint64{seedCertifiableOrg(t, db), seedCertifiableOrg(t, db), seedCertifiableOrg(t, db)}
	for _, id := range ids {
		certifyOrg(t, svc, id)
	}
	repo := repository.NewCertRecordRepository(db)
	recs, err := repo.ProducerListChain()
	require.NoError(t, err)
	require.Len(t, recs, 3)

	require.Equal(t, uint64(1), *recs[0].ProducerChainSeq)
	require.Equal(t, certseal.GenesisSeal, recs[0].PrevSeal)
	for i := 1; i < len(recs); i++ {
		require.Equal(t, uint64(i+1), *recs[i].ProducerChainSeq, "序号必须连续")
		require.Equal(t, recs[i-1].IntegritySeal, recs[i].PrevSeal, "每条都要接上前一条的印章")
	}
}

//  3. 单证书核验：篡改字段并重算摘要（无密钥攻击者）——被带密钥印章抓住。
//     这是 S10 教训在生产者证书上的复现：payload_hash 对得上没用，印章必须对得上。
func TestVerifyOrgCertDetectsFieldTamperThatSealCannotSee(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	orgID := seedCertifiableOrg(t, db)
	certifyOrg(t, svc, orgID)
	rec := latestProducer(t, db, orgID)

	// 攻击者绕过服务，直接改库：把组织认证类型从 PROCESSING_LICENSE 改成 OTHER，
	// 并"好心"把记录的 PayloadHash 也重算成篡改后的值——看起来一切自洽。
	orgRepo := repository.NewOrganizationRepository(db)
	org, err := orgRepo.FindByID(orgID)
	require.NoError(t, err)
	org.CertType = "OTHER"
	require.NoError(t, orgRepo.Update(orgID, map[string]interface{}{"cert_type": "OTHER"}))
	tampered := recomputeProducerHash(org) // 第三方按公示口径独立复算
	require.NoError(t, repository.NewCertRecordRepository(db).Update(rec, map[string]interface{}{
		"payload_hash": tampered, // 重算摘要，但 IntegritySeal 还是旧的
	}))

	resp, err := svc.VerifyOrgCert(orgID)
	require.NoError(t, err)
	require.True(t, resp.ContentMatch, "摘要已重算，所以内容自洽检查会通过")
	require.True(t, resp.SealsChecked, "记录确实带印章")
	require.False(t, resp.SealValid, "但旧印章对不上新摘要——没有密钥伪造不出")
	require.False(t, resp.Verified, "verified 必须 content_match && seal_valid，缺一不可")
}

// 4. 印章不可跨组织移植：把 A 的印章贴到 B 上，B 的核验必须失败。
func TestSealCannotBeTransplantedBetweenOrgs(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	a := seedCertifiableOrg(t, db)
	b := seedCertifiableOrg(t, db)
	certifyOrg(t, svc, a)
	certifyOrg(t, svc, b)
	recA := latestProducer(t, db, a)
	recB := latestProducer(t, db, b)

	// 把 A 的印章直接搬到 B（模拟拿到 A 印章想冒用）。
	require.NoError(t, repository.NewCertRecordRepository(db).Update(recB, map[string]interface{}{
		"integrity_seal": recA.IntegritySeal,
	}))

	respB, err := svc.VerifyOrgCert(b)
	require.NoError(t, err)
	require.False(t, respB.SealValid, "印章是用 A 的 CertNo/seq/摘要签的，对 B 的输入验不过")
	require.False(t, respB.Verified)
}

// 5. 密钥未配置时诚实降级：不上链、不打印章，核验如实上报"未封章、未过"，不假装安全。
func TestDisabledSealerIssuesUnsealedProducerCertHonestly(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvc(db) // 禁用 sealer（无密钥）
	orgID := seedCertifiableOrg(t, db)
	certifyOrg(t, svc, orgID)
	rec := latestProducer(t, db, orgID)
	require.Nil(t, rec.ProducerChainSeq, "降级时不上链")
	require.Equal(t, certseal.AlgoNone, rec.SealAlgo)

	resp, err := svc.VerifyOrgCert(orgID)
	require.NoError(t, err)
	require.False(t, resp.Sealed)
	require.False(t, resp.SealsChecked, "没有印章可验")
	require.False(t, resp.Verified, "绝不对未封章记录谎称 verified")
	require.True(t, resp.ContentMatch, "但透明可复现性仍在（公示口径自洽）")
}

// 6. 存量未封章记录与已封章链共存：legacy 记录不参与链，不污染 sealed 计数与连续性。
func TestLegacyUnsealedProducerCertCoexistsWithChain(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	legacyOrg := seedCertifiableOrg(t, db)
	sealedOrg := seedCertifiableOrg(t, db)

	// 手工插入一条 S11 之前的遗留记录（SealAlgo=NONE，ProducerChainSeq=nil）。
	require.NoError(t, repository.NewCertRecordRepository(db).Create(&model.CertRecord{
		CertNo:      "PC-LEGACY",
		SubjectType: model.CertSubjectProducer,
		SubjectID:   legacyOrg,
		SubjectName: "legacy",
		CarbonKg:    0,
		PayloadHash: "deadbeef",
		VerifyUrl:   "/x",
		IssuedBy:    0,
		IssuedAt:    time.Now().In(period.BusinessZone),
		// ProducerChainSeq 留 nil，SealAlgo 默认 NONE
	}))

	certifyOrg(t, svc, sealedOrg) // 这条走封章路径

	res, err := svc.VerifyOrgChain()
	require.NoError(t, err)
	require.Equal(t, 1, res.Sealed, "只有封章的那条计入链")
	require.Equal(t, 1, res.Count)
	require.True(t, res.SeqContiguous)
	require.True(t, res.SealsValid)
	require.True(t, res.ContentsMatch)
}

// 7. 并发签发保持链连续（乐观并发：唯一索引让抢输者重试，不出现重复/缺口）。
func TestConcurrentProducerIssuanceKeepsChainContiguous(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	const n = 8
	ids := make([]uint64, n)
	for i := 0; i < n; i++ {
		ids[i] = seedCertifiableOrg(t, db)
	}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(orgID uint64) {
			defer wg.Done()
			certifyOrg(t, svc, orgID)
		}(id)
	}
	wg.Wait()

	res, err := svc.VerifyOrgChain()
	require.NoError(t, err)
	require.Equal(t, n, res.Sealed)
	require.True(t, res.SeqContiguous, "并发后仍连续，无缺口无重复")
	require.True(t, res.SealsValid)
	require.Equal(t, uint64(n), res.HeadSeq)
}

// 8. 干净链的全链核验三项全过，链头对外可见。
func TestVerifyOrgChainOnCleanChain(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	for i := 0; i < 3; i++ {
		certifyOrg(t, svc, seedCertifiableOrg(t, db))
	}
	res, err := svc.VerifyOrgChain()
	require.NoError(t, err)
	require.Equal(t, 3, res.Sealed)
	require.True(t, res.ContentsMatch)
	require.True(t, res.SealsChecked)
	require.True(t, res.SealsValid)
	require.True(t, res.SeqContiguous)
	require.Equal(t, uint64(3), res.HeadSeq)
	require.NotEmpty(t, res.HeadSeal)
	require.Nil(t, res.BreakAtSeq)
}

//  9. 篡改一条记录的印章（不动字段、不动摘要）——全链端点抓到 seals_valid=false。
//     这是针对 VerifyOrgChain 印章校验逻辑的变异测试锚点。
func TestVerifyOrgChainDetectsTamperedSeal(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	orgID := seedCertifiableOrg(t, db)
	certifyOrg(t, svc, orgID)
	rec := latestProducer(t, db, orgID)

	// 把印章改成明显伪造的值（保留 payload_hash 与字段不变）。
	require.NoError(t, repository.NewCertRecordRepository(db).Update(rec, map[string]interface{}{
		"integrity_seal": "00deadbeef00deadbeef00deadbeef00deadbeef00deadbeef00deadbeef00de",
	}))

	res, err := svc.VerifyOrgChain()
	require.NoError(t, err)
	require.True(t, res.SealsChecked)
	require.False(t, res.SealsValid, "伪造印章必须被识破")
	require.False(t, res.Verified)
}

// 9b. 删除整行是单证书核验的绝对盲区——被删的那条不会来请求核验。
//     生产者链的序号连续性检查专门抓"删/插/换序"，这里钉住删行场景（与 carbon 链
//     TestVerifyChainDetectsDeletedRecord 同构）：剩下 seq 1,3 出现缺口，必须被抓到。
func TestVerifyOrgChainDetectsDeletedProducerRecord(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)
	ids := []uint64{seedCertifiableOrg(t, db), seedCertifiableOrg(t, db), seedCertifiableOrg(t, db)}
	for _, id := range ids {
		certifyOrg(t, svc, id)
	}
	repo := repository.NewCertRecordRepository(db)
	recs, err := repo.ProducerListChain()
	require.NoError(t, err)
	require.Len(t, recs, 3)

	// 删掉中间那条（seq=2），剩下 seq 1、3，序号出现缺口。
	require.NoError(t, db.Unscoped().Delete(&model.CertRecord{}, recs[1].ID).Error)

	res, err := svc.VerifyOrgChain()
	require.NoError(t, err)
	require.False(t, res.SeqContiguous, "序号出现缺口必须被发现")
	require.False(t, res.Verified, "连续性断裂即整体判定失败")
	require.NotNil(t, res.BreakAtSeq)
	require.Equal(t, uint64(2), *res.BreakAtSeq, "断点报在缺失的序号处")
	require.Contains(t, res.BreakReason, "不连续")
	// 剩下两条记录的字段与印章仍然有效，断裂只来自序号缺口。
	require.True(t, res.ContentsMatch)
	require.True(t, res.SealsValid)
}

// 10. 检查点：链头随每次签发推进。
func TestProducerCheckpointHeadAdvances(t *testing.T) {
	db := newOrgCertDB(t)
	svc := newOrgCertSvcWithSeal(db)

	cp0, err := svc.ProducerCheckpoint()
	require.NoError(t, err)
	require.Equal(t, 0, cp0.Sealed)
	require.Equal(t, uint64(0), cp0.HeadSeq)

	certifyOrg(t, svc, seedCertifiableOrg(t, db))
	certifyOrg(t, svc, seedCertifiableOrg(t, db))

	cp, err := svc.ProducerCheckpoint()
	require.NoError(t, err)
	require.Equal(t, 2, cp.Sealed)
	require.Equal(t, uint64(2), cp.HeadSeq)
	require.NotEmpty(t, cp.HeadSeal)
}
