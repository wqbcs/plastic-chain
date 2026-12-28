package service

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/pkg/certseal"
)

// ===== S10 证书防篡改哈希链：对抗性测试 =====
//
// 这一组测试要证明的不是"功能能跑"，而是**每一种改法都被某一道校验抓住**。
// 三道校验各有盲区，测试按盲区组织：
//
//	改法                          links_intact  contents_match  seals_valid
//	删除整行 / 换序                    ✗ 抓到          ✓              ✓
//	只改字段、不动摘要                   ✓            ✗ 抓到           ✓
//	改字段并重算摘要（无密钥攻击者）          ✓             ✓           ✗ 抓到
//
// 最后一行才是 S10 存在的理由：老实现只有 payload_hash，第三种改法完全无感。

// issueN issues n USER certificates for user 1 and returns them in issue order.
func issueN(t *testing.T, svc CertService, n int) []*model.CertRecord {
	t.Helper()
	out := make([]*model.CertRecord, 0, n)
	for i := 0; i < n; i++ {
		c, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
		require.NoError(t, err)
		out = append(out, c)
	}
	return out
}

// ===== 1. 正常路径：链形成得对 =====

func TestIssuedCertsFormContiguousChain(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	certs := issueN(t, svc, 3)

	require.NotNil(t, certs[0].ChainSeq)
	require.Equal(t, uint64(1), *certs[0].ChainSeq, "第一张证书从 1 开始，不是 0")
	require.Equal(t, certseal.GenesisSeal, certs[0].PrevSeal,
		"链首必须是显式的 GENESIS 而不是空串——空串会让'抹掉 prev_seal'伪装成新链起点")

	for i := 1; i < len(certs); i++ {
		require.Equal(t, uint64(i+1), *certs[i].ChainSeq, "序号必须连续")
		require.Equal(t, certs[i-1].IntegritySeal, certs[i].PrevSeal, "每条都要接上前一条的印章")
	}
	for _, c := range certs {
		require.Equal(t, certseal.AlgoHMACChainV1, c.SealAlgo)
		require.Len(t, c.IntegritySeal, 64, "HMAC-SHA256 hex = 64 chars")
	}
}

func TestVerifyChainAcceptsCleanChain(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	issueN(t, svc, 3)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.True(t, res.LinksIntact)
	require.True(t, res.ContentsMatch)
	require.True(t, res.SealsChecked)
	require.True(t, res.SealsValid)
	require.Equal(t, 3, res.Sealed)
	require.Equal(t, int64(0), res.Unsealed)
	require.Equal(t, uint64(3), res.HeadSeq)
	require.Nil(t, res.BreakAtSeq)
	require.Empty(t, res.BreakReason)
}

// ===== 2. 结构性改动：只有走全链才抓得到 =====

// 删掉一整行是单证书校验的绝对盲区——**被删的那张不会来请求校验**。
func TestVerifyChainDetectsDeletedRecord(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 3)

	require.NoError(t, db.Unscoped().Delete(&model.CertRecord{}, certs[1].ID).Error)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.False(t, res.LinksIntact, "序号出现缺口必须被发现")
	require.NotNil(t, res.BreakAtSeq)
	require.Equal(t, uint64(3), *res.BreakAtSeq, "断点报在第一条接不上的记录处")
	require.Contains(t, res.BreakReason, "不连续")
}

// 抹掉链首的 prev_seal，想把"前面还有记录"伪装成"这就是链的起点"。
func TestVerifyChainDetectsTruncatedHead(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 3)

	// 删掉第 1 条，再把第 2 条的 prev_seal 改成 GENESIS 伪装成链首。
	require.NoError(t, db.Unscoped().Delete(&model.CertRecord{}, certs[0].ID).Error)
	require.NoError(t, db.Model(&model.CertRecord{}).Where("id = ?", certs[1].ID).
		Update("prev_seal", certseal.GenesisSeal).Error)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.False(t, res.LinksIntact, "链从 seq=2 开始，序号缺口暴露了截断")
	require.False(t, res.SealsValid, "prev_seal 被改，该行的 HMAC 也随之失效")
}

// 改 prev_seal（插入/替换/换序的共同特征）。
func TestVerifyChainDetectsBrokenLink(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 3)

	require.NoError(t, db.Model(&model.CertRecord{}).Where("id = ?", certs[2].ID).
		Update("prev_seal", "deadbeef").Error)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.False(t, res.LinksIntact)
	require.NotNil(t, res.BreakAtSeq)
	require.Equal(t, uint64(3), *res.BreakAtSeq)
	require.Contains(t, res.BreakReason, "prev_seal")
}

// ===== 3. 内容改动：印章的盲区，靠重算摘要补上 =====

// 只改 carbon_kg、不动 payload_hash。印章封的是摘要，所以印章照样验得过——
// 这正是实现阶段被既有对抗测试打脸的地方，必须有专测钉住。
func TestVerifyChainDetectsFieldTamperThatSealCannotSee(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 2)

	require.NoError(t, db.Model(&model.CertRecord{}).Where("id = ?", certs[0].ID).
		Update("carbon_kg", 999.9).Error)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.False(t, res.ContentsMatch, "字段与摘要对不上必须被发现")
	require.True(t, res.SealsValid, "印章封的是摘要，摘要没动所以印章仍然有效——这就是它的盲区")
	require.True(t, res.LinksIntact, "结构没被动")
	require.Contains(t, res.BreakReason, "摘要不符")
}

// ===== 4. 有摘要但无密钥的攻击者：S10 存在的理由 =====

// 攻击者拿到数据库写权限，改了数据**并且**老老实实重算了 payload_hash。
// 老实现（只有 payload_hash）对此完全无感——摘要自洽，校验通过。
// 有了 HMAC 印章之后，他没有 CERT_SEAL_KEY 就补不出新印章。
func TestSealCatchesAttackerWhoRecomputesTheHash(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 2)

	victim := certs[0]
	forgedCarbon := 999.9
	forgedHash := computeCertPayloadHash(
		victim.SubjectType, victim.SubjectID, forgedCarbon, victim.IssuedAt.In(period.BusinessZone))

	require.NoError(t, db.Model(&model.CertRecord{}).Where("id = ?", victim.ID).
		Updates(map[string]any{"carbon_kg": forgedCarbon, "payload_hash": forgedHash}).Error)

	// 单证书校验：内容自洽（攻击者重算过），但印章崩了。
	single, err := svc.VerifyCert(victim.CertNo)
	require.NoError(t, err)
	require.True(t, single.ContentMatch,
		"无密钥摘要挡不住这种改法——这正是老实现把'可复现'讲成'防篡改'的错处")
	require.False(t, single.SealValid, "没有服务端密钥就补不出印章")
	require.False(t, single.Verified, "整体判定必须失败")
	require.Contains(t, single.Note, "印章")

	// 全链校验：结构完整、内容自洽，唯独印章不过。
	chain, err := svc.VerifyChain()
	require.NoError(t, err)
	require.True(t, chain.LinksIntact)
	require.True(t, chain.ContentsMatch)
	require.False(t, chain.SealsValid)
	require.NotNil(t, chain.BreakAtSeq)
}

// 攻击者拿到密钥之外的一切，想用另一张证书的印章来顶替。
// 长度前缀分帧保证了印章与 (seq, prev_seal, cert_no, payload_hash) 死绑。
func TestSealCannotBeTransplantedBetweenCerts(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 2)

	require.NoError(t, db.Model(&model.CertRecord{}).Where("id = ?", certs[0].ID).
		Update("integrity_seal", certs[1].IntegritySeal).Error)

	res, err := svc.VerifyCert(certs[0].CertNo)
	require.NoError(t, err)
	require.False(t, res.SealValid, "挪用别张证书的印章必须失败")
}

// ===== 5. 诚实降级：没配密钥时不许假装安全 =====

func TestDisabledSealerIssuesUnsealedCertsHonestly(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvcWithKey(db, "") // 未配置 CERT_SEAL_KEY

	cert, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)
	require.Nil(t, cert.ChainSeq, "不上链")
	require.Empty(t, cert.IntegritySeal, "不打印章")
	require.Equal(t, certseal.AlgoNone, cert.SealAlgo, "降级状态随数据落盘，事后可查")

	res, err := svc.VerifyCert(cert.CertNo)
	require.NoError(t, err)
	require.True(t, res.ContentMatch)
	require.False(t, res.SealValid, "没有印章就不能报 seal_valid=true")
	require.Equal(t, certseal.AlgoNone, res.SealAlgo)
	require.Contains(t, res.Note, "未携带防篡改印章",
		"note 必须让读者看懂这张证书只有无密钥摘要")

	chain, err := svc.VerifyChain()
	require.NoError(t, err)
	require.False(t, chain.SealsChecked, "没查就要说没查")
	require.False(t, chain.SealsValid)
	require.Equal(t, int64(1), chain.Unsealed, "未上链数量必须对外可见，否则'全链完好'是误导")
	require.Equal(t, 0, chain.Sealed)
}

// 密钥丢失（轮换失误 / 迁移遗漏）时，已有印章的证书不能被报成"篡改"，
// 也不能被报成"通过"——必须报"未校验"。
func TestSealedCertWithMissingKeyReportsUncheckedNotFailed(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	sealed := newCertSvc(db)
	cert, err := sealed.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)

	keyless := newCertSvcWithKey(db, "")
	res, err := keyless.VerifyCert(cert.CertNo)
	require.NoError(t, err)
	require.False(t, res.SealValid, "无密钥不能声称验过")
	require.True(t, res.ContentMatch)
	require.True(t, res.Verified, "退回内容自洽这一档，而不是判定为篡改")
	require.Contains(t, res.Note, "未配置校验密钥")
}

// ===== 6. 存量证书：S10 之前签发的行必须能共存 =====

// nullable chain_seq 的意义：多行 NULL 在 MySQL / SQLite 的唯一索引下都合法。
// 若用 0 作默认值，第二条存量记录就会被唯一索引直接拒掉。
func TestLegacyUnsealedCertsCoexistWithChain(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)

	for i := 0; i < 3; i++ {
		legacy := &model.CertRecord{
			CertNo:      fmt.Sprintf("CERT-LEGACY-%d", i),
			SubjectType: model.CertSubjectUser,
			SubjectID:   1,
			CarbonKg:    float64(i),
			IssuedAt:    time.Now().In(period.BusinessZone),
			PayloadHash: "legacy-hash",
			SealAlgo:    certseal.AlgoNone,
		}
		require.NoError(t, db.Create(legacy).Error, "多条 chain_seq=NULL 必须都能落库")
	}

	svc := newCertSvc(db)
	issueN(t, svc, 2)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.Equal(t, 2, res.Sealed)
	require.Equal(t, int64(3), res.Unsealed)
	require.True(t, res.LinksIntact, "存量证书不参与链，不能把链首顶掉")
	require.Equal(t, uint64(1), *firstSeq(t, db), "新链仍然从 1 开始")
	require.Contains(t, res.Note, "存量")
}

func firstSeq(t *testing.T, db *gorm.DB) *uint64 {
	t.Helper()
	var c model.CertRecord
	require.NoError(t, db.Where("chain_seq IS NOT NULL").Order("chain_seq ASC").First(&c).Error)
	return c.ChainSeq
}

// ===== 7. 并发追加：唯一索引 + 重试，不许出现重号或缺口 =====

func TestConcurrentIssuanceKeepsChainContiguous(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
			errs[idx] = err
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		require.NoError(t, err, "第 %d 笔签发失败：乐观并发的重试次数可能不够", i)
	}

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.Equal(t, n, res.Sealed, "%d 笔并发签发必须全部上链，无一丢失", n)
	require.True(t, res.LinksIntact, "并发不得产生重号或缺口：%s", res.BreakReason)
	require.True(t, res.SealsValid)
	require.Equal(t, uint64(n), res.HeadSeq)
}

// ===== 8. 可公示链头 =====

func TestCheckpointReportsHead(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)
	certs := issueN(t, svc, 3)

	cp, err := svc.Checkpoint()
	require.NoError(t, err)
	require.Equal(t, certseal.AlgoHMACChainV1, cp.Algo)
	require.Equal(t, uint64(3), cp.HeadSeq)
	require.Equal(t, certs[2].IntegritySeal, cp.HeadSeal)
	require.Equal(t, int64(3), cp.Sealed)
	require.Equal(t, int64(0), cp.Unsealed)
	require.NotEmpty(t, cp.Generated)
	require.Contains(t, cp.Note, "平台之外", "必须说清锚点要公示到平台控制不了的地方")
}

// 链头必须随每次签发前进，否则"公示一次就一劳永逸"，锚点失去意义。
func TestCheckpointHeadAdvancesWithEachIssue(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	issueN(t, svc, 1)
	first, err := svc.Checkpoint()
	require.NoError(t, err)

	issueN(t, svc, 1)
	second, err := svc.Checkpoint()
	require.NoError(t, err)

	require.NotEqual(t, first.HeadSeal, second.HeadSeal)
	require.Equal(t, first.HeadSeq+1, second.HeadSeq)
}

func TestCheckpointOnEmptyChain(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	cp, err := svc.Checkpoint()
	require.NoError(t, err)
	require.Equal(t, uint64(0), cp.HeadSeq)
	require.Empty(t, cp.HeadSeal)
	require.Contains(t, cp.Note, "暂无")
}

func TestVerifyChainOnEmptyChain(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	res, err := svc.VerifyChain()
	require.NoError(t, err)
	require.Equal(t, 0, res.Sealed)
	require.True(t, res.LinksIntact, "空链是完整的，不是断的")
	require.Nil(t, res.BreakAtSeq)
}
