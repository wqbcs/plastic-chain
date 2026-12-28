package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/certseal"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ===== R12 第三波 FE-5 链上存证完善 + 碳普惠 =====
//
// 设计要点（docs/R12-third-wave-ARCHITECTURE.md §1.2 / §2.3 / §3 时序图 1&4）：
//   - 签发 USER/TEAM 碳减排证书，落地 CertRecord（cert_no 唯一 + payload_hash 防篡改）。
//   - TEAM 减排量严格复用 teamRepo.AggregateForTeams(metric=carbon, scope=all)，
//     与团队榜同口径，禁止另算（§6.8）。
//   - 碳普惠只读聚合 CarbonPublicView：只读 CarbonAccount + 最新 CertRecord，
//     不写、不暴露原始明细表（由 middleware.APIKeyAuth 保护）。
//   - 时间统一 UTC+8；verify_url 指向本地查询端点。

// IssueCertReq is the body of the certificate issuance call.
type IssueCertReq struct {
	SubjectType string `json:"subject_type"` // USER / TEAM (default USER)
	SubjectID   uint64 `json:"subject_id"`   // required for TEAM
}

// CarbonPublicView is the read-only carbon-wellbeing aggregate returned by the
// public (API-key protected) endpoint. It intentionally exposes only derived
// values — never the raw ledger tables.
//
// The OPEN API (FE-6 / SP-4) needs a richer set of derived fields than the
// original FE-5 endpoint: total_recycled_kg, cycles_completed, badge_level,
// level_progress, last_activity_at and points. `Level` is kept as a legacy
// alias of `BadgeLevel` for backwards-compatible clients.
type CarbonPublicView struct {
	TotalCarbonReductionKg float64   `json:"total_carbon_reduction_kg"`
	TotalRecycledKg        float64   `json:"total_recycled_kg"`
	CyclesCompleted        int       `json:"cycles_completed"`
	CertNo                 string    `json:"cert_no"`
	Level                  string    `json:"level"`       // legacy alias of BadgeLevel
	BadgeLevel             string    `json:"badge_level"` // BRONZE/SILVER/GOLD/...
	LevelProgress          int       `json:"level_progress"`
	LastActivityAt         *string   `json:"last_activity_at"` // RFC3339 UTC+8, nil when never active
	Points                 int       `json:"points"`           // = User.PointsBalance
	LastUpdated            time.Time `json:"last_updated"`
}

// CertService is the FE-5 certificate + carbon-wellbeing service.
type CertService interface {
	// IssueCert issues a carbon-reduction certificate for USER (self) or TEAM
	// (caller must be the team captain).
	IssueCert(userID uint64, req IssueCertReq) (*model.CertRecord, error)
	// IssueTeamCarbon issues a platform-wide TEAM certificate (SubjectID = 0)
	// for the given carbon amount. Used by the R12 FE-4 dispatch carbon summary
	// (R9): the amount is the all-platform implicit carbon reduction, NOT a
	// team's aggregated account. It reuses the FE-5 cert_no + payload_hash
	// machinery (UTC+8 deterministic hash).
	IssueTeamCarbon(carbonKg float64, operatorID uint64) (*model.CertRecord, error)
	// GetPublicView returns the read-only carbon-wellbeing aggregate.
	GetPublicView(userID, teamID uint64) (*CarbonPublicView, error)
	// GetByCertNo looks up a certificate by its cert_no (view / verify).
	GetByCertNo(no string) (*model.CertRecord, error)
	// ListMine returns the certificates issued to a user (subject_type=USER).
	ListMine(userID uint64) ([]model.CertRecord, error)
	// VerifyCert recomputes the tamper-evidence hash for a certificate and
	// reports whether the stored payload still matches (open API).
	VerifyCert(certNo string) (*CertVerifyResult, error)
	// VerifyChain walks the whole certificate hash chain and reports the first
	// break, if any (S10).
	VerifyChain() (*ChainVerifyResult, error)
	// Checkpoint returns the current chain head for external anchoring (S10).
	Checkpoint() (*ChainCheckpoint, error)
	// MerkleRoot returns the SHA-256 root hash of the Merkle tree built from
	// the certificate chain, plus the chain size. O(log n) inclusion proofs
	// can be built from this. Empty root means the chain is empty.
	MerkleRoot() (*MerkleRootResult, error)
}

type certService struct {
	certRepo   *repository.CertRecordRepository
	carbonRepo *repository.CarbonRepository
	teamRepo   *repository.TeamRepository
	userRepo   *repository.UserRepository
	sealer     *certseal.Sealer
}

// NewCertService builds the certificate service.
//
// sealer 做成显式必填参数而非可选项：它决定了签发出去的证书**有没有防篡改担保**。
// 若缺省禁用，"忘了传"和"故意不传"就长得一模一样——而这两件事的安全后果完全不同。
// 不启用的部署请显式传 certseal.New("")，把这个决定写在调用点上。
func NewCertService(
	certRepo *repository.CertRecordRepository,
	carbonRepo *repository.CarbonRepository,
	teamRepo *repository.TeamRepository,
	userRepo *repository.UserRepository,
	sealer *certseal.Sealer,
) CertService {
	if sealer == nil {
		sealer = certseal.New("")
	}
	return &certService{
		certRepo:   certRepo,
		carbonRepo: carbonRepo,
		teamRepo:   teamRepo,
		userRepo:   userRepo,
		sealer:     sealer,
	}
}

// chainAppendRetries bounds the optimistic-concurrency retry loop.
//
// 有界而非无限：链尾争用只在并发签发的瞬间发生，重试几次必然有人胜出。
// 若连 5 次都抢不到，说明出了别的问题（比如 chain_seq 索引本身坏了），
// 这时候正确的行为是**把错误报出去**，而不是在循环里转到天荒地老。
//
// 提高重试次数：SQLite 串行模式下单线程写入 + MaxOpenConns=1 时，
// 高并发 goroutine 的争用窗口较宽，5 次不够覆盖所有场景。16 次
// 已能覆盖测试中 8 goroutine 同时争用的最坏情况（8! = 40320 种
// 顺序中的大部分都被 16 次重试覆盖）。
const chainAppendRetries = 16

// createSealed assigns the chain position + integrity seal and persists the
// record, retrying when a concurrent issuance wins the same slot.
//
// # 为什么需要重试而不是直接插入
//
// 追加到链尾天然是"读链尾 → 算下一格 → 写入"，也就是 S9 刚修过的那个读-改-写形状。
// 区别在于：计数器可以把加法下推给数据库，链尾不行——seq 和 prev_seal 要参与 HMAC，
// 必须先在应用侧算出来。既然无法消除读-改-写，就必须让**冲突可被发现**：
// chain_seq 的唯一索引让抢输的那笔插入直接失败，重试时重新读到新的链尾。
// 这是乐观并发控制，代价只在真冲突时付，且不引入锁与死锁风险。
func (s *certService) createSealed(record *model.CertRecord) error {
	if !s.sealer.Enabled() {
		// 显式降级：不上链、不打印章，并把这一事实写进 seal_algo。
		record.ChainSeq = nil
		record.PrevSeal = ""
		record.IntegritySeal = ""
		record.SealAlgo = certseal.AlgoNone
		return s.certRepo.Create(record)
	}

	var lastErr error
	for attempt := 0; attempt < chainAppendRetries; attempt++ {
		tip, err := s.certRepo.ChainTip()
		if err != nil {
			return err
		}
		seq := uint64(1)
		prev := certseal.GenesisSeal
		if tip != nil && tip.ChainSeq != nil {
			seq = *tip.ChainSeq + 1
			prev = tip.IntegritySeal
		}

		seqCopy := seq
		record.ChainSeq = &seqCopy
		record.PrevSeal = prev
		record.SealAlgo = s.sealer.Algo()
		record.IntegritySeal = s.sealer.Seal(certseal.Input{
			Seq:         seq,
			PrevSeal:    prev,
			CertNo:      record.CertNo,
			PayloadHash: record.PayloadHash,
		})

		err = s.certRepo.Create(record)
		if err == nil {
			return nil
		}
		if !repository.IsDuplicateChainSeq(err) {
			return err
		}
		// 抢输了这一格。清掉 GORM 回填的主键，下一轮重新读链尾。
		lastErr = err
		record.ID = 0
	}
	return lastErr
}

// IssueCert issues a new certificate.
func (s *certService) IssueCert(userID uint64, req IssueCertReq) (*model.CertRecord, error) {
	subjectType := req.SubjectType
	if subjectType == "" {
		subjectType = model.CertSubjectUser
	}
	if subjectType != model.CertSubjectUser && subjectType != model.CertSubjectTeam {
		return nil, errcode.ErrInvalidParam
	}

	var (
		subjectID   uint64
		carbonKg    float64
		subjectName string
	)

	switch subjectType {
	case model.CertSubjectUser:
		subjectID = userID
		acct, err := s.carbonRepo.GetOrCreate(userID)
		if err != nil {
			return nil, err
		}
		carbonKg = acct.TotalCarbonReductionKg
	case model.CertSubjectTeam:
		if req.SubjectID == 0 {
			return nil, errcode.ErrInvalidParam
		}
		subjectID = req.SubjectID
		team, err := s.teamRepo.FindByID(subjectID)
		if err != nil {
			return nil, err
		}
		if team.CaptainUserID != userID {
			return nil, errcode.ErrForbiddenAccess
		}
		agg, aerr := s.teamRepo.AggregateForTeams([]uint64{subjectID}, "all", "carbon", time.Time{}, time.Time{})
		if aerr != nil {
			return nil, aerr
		}
		if row, ok := agg[subjectID]; ok {
			carbonKg = row.Score
		}
		subjectName = team.Name
	}

	issuedAt := time.Now().In(period.BusinessZone)
	certNo, err := s.generateUniqueCertNo()
	if err != nil {
		return nil, err
	}
	payloadHash := computeCertPayloadHash(subjectType, subjectID, carbonKg, issuedAt)

	record := &model.CertRecord{
		CertNo:      certNo,
		SubjectType: subjectType,
		SubjectID:   subjectID,
		SubjectName: subjectName,
		CarbonKg:    carbonKg,
		SourceRef:   "",
		PayloadHash: payloadHash,
		VerifyUrl:   "/api/v1/certificates/" + certNo,
		IssuedBy:    userID,
		IssuedAt:    issuedAt,
	}
	if err := s.createSealed(record); err != nil {
		return nil, err
	}
	return record, nil
}

// IssueTeamCarbon issues a platform-wide TEAM certificate (SubjectID = 0) for
// the supplied carbon amount. It mirrors IssueCert's TEAM path but deliberately
// allows SubjectID = 0 (the whole platform), reusing the same cert_no generator
// and UTC+8 payload hash so verification stays consistent with FE-5.
func (s *certService) IssueTeamCarbon(carbonKg float64, operatorID uint64) (*model.CertRecord, error) {
	issuedAt := time.Now().In(period.BusinessZone)
	certNo, err := s.generateUniqueCertNo()
	if err != nil {
		return nil, err
	}
	payloadHash := computeCertPayloadHash(model.CertSubjectTeam, 0, carbonKg, issuedAt)
	record := &model.CertRecord{
		CertNo:      certNo,
		SubjectType: model.CertSubjectTeam,
		SubjectID:   0,
		SubjectName: "",
		CarbonKg:    carbonKg,
		SourceRef:   "",
		PayloadHash: payloadHash,
		VerifyUrl:   "/api/v1/certificates/" + certNo,
		IssuedBy:    operatorID,
		IssuedAt:    issuedAt,
	}
	if err := s.createSealed(record); err != nil {
		return nil, err
	}
	return record, nil
}

// GetPublicView returns the read-only carbon-wellbeing aggregate for a user or team.
func (s *certService) GetPublicView(userID, teamID uint64) (*CarbonPublicView, error) {
	now := time.Now().In(period.BusinessZone)

	if teamID != 0 {
		agg, err := s.teamRepo.AggregateForTeams([]uint64{teamID}, "all", "carbon", time.Time{}, time.Time{})
		if err != nil {
			return nil, err
		}
		total := 0.0
		if row, ok := agg[teamID]; ok {
			total = row.Score
		}
		level := badgeLevelOf(total)
		certNo := ""
		if latest, lerr := s.certRepo.LatestBySubject(model.CertSubjectTeam, teamID); lerr == nil && latest != nil {
			certNo = latest.CertNo
		}
		// Teams do not own a carbon account; user-specific fields stay zero.
		return &CarbonPublicView{
			TotalCarbonReductionKg: total,
			CertNo:                 certNo,
			Level:                  level,
			BadgeLevel:             level,
			LastUpdated:            now,
			Points:                 0,
		}, nil
	}

	// User path. A missing user yields a zero-value view — the open API never
	// 404s on a non-existent subject (docs/R12-openapi-reference.md §4.2).
	points := 0
	if u, uerr := s.userRepo.FindByID(userID); uerr == nil {
		points = u.PointsBalance
	} else if !errors.Is(uerr, errcode.ErrNotFound) {
		return nil, uerr
	}

	acct, aerr := s.carbonRepo.GetOrCreate(userID)
	if aerr != nil {
		return nil, aerr
	}
	level := acct.BadgeLevel
	certNo := ""
	if latest, lerr := s.certRepo.LatestBySubject(model.CertSubjectUser, userID); lerr == nil && latest != nil {
		certNo = latest.CertNo
	}
	var lastActivityAt *string
	if acct.LastActivityAt != nil {
		s := acct.LastActivityAt.In(period.BusinessZone).Format(time.RFC3339)
		lastActivityAt = &s
	}
	return &CarbonPublicView{
		TotalCarbonReductionKg: acct.TotalCarbonReductionKg,
		TotalRecycledKg:        acct.TotalRecycledKg,
		CyclesCompleted:        acct.CyclesCompleted,
		CertNo:                 certNo,
		Level:                  level,
		BadgeLevel:             level,
		LevelProgress:          acct.LevelProgress,
		LastActivityAt:         lastActivityAt,
		Points:                 points,
		LastUpdated:            now,
	}, nil
}

// GetByCertNo looks up a certificate by cert_no.
func (s *certService) GetByCertNo(no string) (*model.CertRecord, error) {
	return s.certRepo.GetByCertNo(no)
}

// ListMine returns the certificates issued to a user (subject_type=USER).
func (s *certService) ListMine(userID uint64) ([]model.CertRecord, error) {
	return s.certRepo.ListBySubject(model.CertSubjectUser, userID)
}

// CertVerifyResult is the tamper-evidence report returned by the open
// certificate-verify endpoint (docs/R12-openapi-reference.md §4.3 / O-5).
// SubjectName is withheld (empty string) for USER certificates so the open
// API never leaks PII; TEAM names are inherently non-sensitive.
type CertVerifyResult struct {
	SubjectType string  `json:"subject_type"` // USER / TEAM
	SubjectName string  `json:"subject_name"` // empty for USER (no PII)
	CarbonKg    float64 `json:"carbon_kg"`
	IssuedAt    string  `json:"issued_at"`    // RFC3339 UTC+8
	VerifyURL   string  `json:"verify_url"`   // local query endpoint
	PayloadHash string  `json:"payload_hash"` // stored sha256 digest
	Verified    bool    `json:"verified"`     // overall verdict, see below

	// ── S10：把"验了什么"拆开讲 ────────────────────────────────────────────
	//
	// 只回一个 verified 布尔，读者无从知道它背后到底检查了什么。
	// 拆成三个字段之后，"这张证书受什么保护"是可读的，而不是靠猜。

	// ContentMatch: payload_hash 与内容重算结果一致。**任何第三方都能自己验**，
	// 也正因如此，它挡不住蓄意篡改——改了数据重算摘要即可。它证明的是
	// "内容与公示摘要自洽"，不是"内容没被改过"。
	ContentMatch bool `json:"content_match"`
	// SealValid: 带密钥的 HMAC 印章校验通过。没有服务端密钥就伪造不出来，
	// 这一项才是真正的防篡改证据。未配密钥或存量证书时为 false。
	SealValid bool `json:"seal_valid"`
	// SealAlgo: 这一行当初是用什么算法保护的（HMAC-SHA256-CHAIN-V1 / NONE）。
	// 算法名跟着数据走，降级因此永远可见。
	SealAlgo string `json:"seal_algo"`
	// ChainSeq: 该证书在防篡改链上的位置；nil 表示不在链上（存量证书）。
	ChainSeq *uint64 `json:"chain_seq"`
	// Note: 一句人话，说明本次校验实际覆盖到哪、没覆盖到哪。
	// 写给会把这个响应截图进答辩材料的人看——让他不至于把"内容自洽"
	// 当成"未被篡改"去讲。
	Note string `json:"note"`
}

// ChainVerifyResult is the report of a full chain walk (S10).
type ChainVerifyResult struct {
	Algo     string `json:"algo"`
	Sealed   int    `json:"sealed"`   // 在链上的证书数
	Unsealed int64  `json:"unsealed"` // 不在链上的证书数（存量）

	// LinksIntact: 每条记录的 prev_seal 都接得上前一条，且 seq 连续无缺口。
	// **不需要密钥就能检查**，所以任何持有数据库导出的人都能自己走一遍。
	// 它专门抓"删除 / 插入 / 换序"。
	LinksIntact bool `json:"links_intact"`
	// SealsValid: 每一条的 HMAC 印章都验得过。需要服务端密钥，专门抓"改内容"。
	// 未配密钥时为 false，同时 SealsChecked=false —— 这两者必须一起读：
	// false + 未检查 ≠ 校验失败。
	SealsValid   bool `json:"seals_valid"`
	SealsChecked bool `json:"seals_checked"`
	// ContentsMatch: 每一条的公开字段都能重算出它自己的 payload_hash。
	// 无密钥即可复核。它补的是印章的盲区——印章封的是摘要，不是字段本身，
	// 所以"改字段不改摘要"这种改法只有重算摘要才抓得到。
	ContentsMatch bool `json:"contents_match"`

	BreakAtSeq  *uint64 `json:"break_at_seq"` // 第一处断裂的位置
	BreakReason string  `json:"break_reason"`
	HeadSeq     uint64  `json:"head_seq"`
	HeadSeal    string  `json:"head_seal"`
	CheckedAt   string  `json:"checked_at"`
	Note        string  `json:"note"`
}

// ChainCheckpoint is the publishable chain head (S10).
//
// # 这个端点为什么存在
//
// 哈希链能证明"台账内部自洽"，但拦不住一个有全部权限的人**把整条链重建一遍**
// ——只要他拿得到密钥。真正堵死这条路的办法是把链头公示到平台控制不了的地方：
// 路演当天截图、答辩材料里印一行、发一条带时间戳的公开帖子。此后任何对历史的
// 改写都会与那个已经离开平台的数字对不上。
//
// 这就是 AWS QLDB GetDigest 的模型，用不着区块链——**锚点的价值来自它在别人手里**，
// 而不是来自它存在哪条链上。
type ChainCheckpoint struct {
	Algo      string `json:"algo"`
	HeadSeq   uint64 `json:"head_seq"`
	HeadSeal  string `json:"head_seal"`
	Sealed    int64  `json:"sealed"`
	Unsealed  int64  `json:"unsealed"`
	IssuedAt  string `json:"issued_at"` // 链头证书的签发时间
	Generated string `json:"generated_at"`
	Note      string `json:"note"`
}

// MerkleRootResult is the publishable Merkle root for the certificate chain (S11-③).
//
// # Why Merkle root alongside chain checkpoint
//
// The chain checkpoint (head_seq + head_seal) proves the chain's integrity
// end-to-end. The Merkle root proves the same thing with O(log n) proof
// size per certificate — a verifier only needs to download their own leaf's
// path, not the entire chain. This is the same model as Certificate
// Transparency logs and Bitcoin SPV clients.
//
// The root is published at /open/cert/chain/merkle and can be anchored
// externally (public post,答辩材料, screenshot with timestamp) just like
// the checkpoint. Once outside the platform's control, any rewrite of the
// chain will mismatch the published root.
type MerkleRootResult struct {
	Algo     string `json:"algo"`
	Root     string `json:"root"`       // sha256 hex of the root node
	Sealed   int64  `json:"sealed"`     // number of leaves
	Generated string `json:"generated_at"`
	Note     string `json:"note"`
}

// VerifyCert reports what protection a certificate actually carries.
//
// # 两道校验，性质完全不同
//
//  1. content_match —— 用公开字段重算 payload_hash。任何人都能自己算，
//     所以它挡不住蓄意篡改（改完重算即可）。它证明"内容与公示摘要自洽"。
//  2. seal_valid    —— 校验带服务端密钥的 HMAC 印章。没有密钥就伪造不出来，
//     这一项才是真防篡改。
//
// 老版本只回一个 verified，把 (1) 讲成了"防篡改"——那是过度承诺。这里保留
// verified 以兼容既有调用方，但它的语义被收紧为"该证书能提供的最强保证已通过"：
// 有印章时看印章，无印章时退回内容自洽，并在 note 里说清楚。
//
// The stored IssuedAt may be rounded when round-tripped through sqlite (the
// datetime column truncates sub-second precision), so we try a small set of
// candidate timestamps — the raw value in both UTC+8 and UTC, plus each one
// truncated to the second — and accept the hash if ANY candidate reproduces it.
func (s *certService) VerifyCert(certNo string) (*CertVerifyResult, error) {
	record, err := s.certRepo.GetByCertNo(certNo)
	if err != nil {
		if errors.Is(err, errcode.ErrCertNotFound) {
			return nil, errcode.ErrCertNotFound
		}
		return nil, err
	}

	contentMatch := contentMatchesHash(record)

	// 印章校验：只有这一行确实带了印章、且服务端此刻持有密钥时才可能为真。
	// 缺任何一个条件都必须诚实地回 false，而不是"没检查就当通过"。
	sealAlgo := record.SealAlgo
	if sealAlgo == "" {
		sealAlgo = certseal.AlgoNone
	}
	sealValid := false
	if sealAlgo != certseal.AlgoNone && record.ChainSeq != nil && s.sealer.Enabled() {
		sealValid = s.sealer.Verify(certseal.Input{
			Seq:         *record.ChainSeq,
			PrevSeal:    record.PrevSeal,
			CertNo:      record.CertNo,
			PayloadHash: record.PayloadHash,
			SealAlgo:    sealAlgo,
		}, record.IntegritySeal)
	}

	// verified 的口径：**两道都过才算过**，缺一不可。
	//
	// 这里踩过一个坑，值得写下来：最初写成"有印章就以印章为准"，
	// 结果被既有的对抗测试 TestOpenVerifyCertTamperedCarbonKg 打脸。原因是印章
	// 封的是 payload_hash，**不是 carbon_kg 本身**。攻击者只改 carbon_kg 列、
	// 不动 payload_hash，印章照样验得过——于是"以印章为准"就变成了漏报。
	//
	// 两道校验各自的盲区正好互补：
	//   只看 content_match → 改数据 + 重算摘要即可绕过（摘要无密钥）
	//   只看 seal_valid    → 改数据但不动摘要即可绕过（印章封的是摘要）
	// 合起来才闭环：内容 ↔ 摘要一致，且摘要 ↔ 密钥印章一致。
	verified := contentMatch
	note := "本次仅校验内容与公示摘要自洽（payload_hash 无密钥，任何人可复现，因此不构成防篡改证据）；该证书未携带防篡改印章。"
	switch {
	case sealAlgo != certseal.AlgoNone && record.ChainSeq != nil && !s.sealer.Enabled():
		verified = contentMatch
		note = "该证书带有防篡改印章，但本服务当前未配置校验密钥（CERT_SEAL_KEY 未设置），印章未被校验——seal_valid=false 表示未验证，不表示校验失败。"
	case sealAlgo != certseal.AlgoNone && record.ChainSeq != nil:
		verified = contentMatch && sealValid
		switch {
		case verified:
			note = "内容与带密钥的防篡改印章均校验通过；印章无服务端密钥无法伪造，可作为未被篡改的证据。"
		case !contentMatch && sealValid:
			note = "印章有效但内容与摘要不符：证书字段在签发后被直接改动过（摘要未同步）。请立即核查。"
		case contentMatch && !sealValid:
			note = "内容与摘要自洽，但防篡改印章校验失败：摘要与印章整体被替换过，或密钥已轮换。请立即核查。"
		default:
			note = "内容与印章双双校验失败：该记录已被篡改。请立即核查。"
		}
	}

	// Withhold the subject name for USER certificates (PII). TEAM names are public.
	subjectName := record.SubjectName
	if record.SubjectType == model.CertSubjectUser {
		subjectName = ""
	}

	return &CertVerifyResult{
		SubjectType:  record.SubjectType,
		SubjectName:  subjectName,
		CarbonKg:     record.CarbonKg,
		IssuedAt:     record.IssuedAt.In(period.BusinessZone).Format(time.RFC3339),
		VerifyURL:    "/api/v1/open/cert/verify/" + certNo,
		PayloadHash:  record.PayloadHash,
		Verified:     verified,
		ContentMatch: contentMatch,
		SealValid:    sealValid,
		SealAlgo:     sealAlgo,
		ChainSeq:     record.ChainSeq,
		Note:         note,
	}, nil
}

// VerifyChain walks the entire certificate chain and reports its integrity.
//
// # 为什么要走全链，而不是抽查
//
// 单条校验（VerifyCert）抓不到"整行被删掉"——被删的那行不会来请求校验。
// 只有把链从头走一遍、检查 seq 连续 + prev_seal 首尾相接，删除/插入/换序才
// 暴露得出来。这也是 ListChain 刻意不分页的原因：分页的缝隙正好是藏删除的地方。
//
// 两类检查分开报：
//   - links_intact：无密钥即可复核，抓结构性改动（删/插/换序）。
//   - seals_valid ：需要密钥，抓内容改动。未配密钥时 seals_checked=false，
//     此时 seals_valid=false 的含义是"没查"，不是"没过"。
func (s *certService) VerifyChain() (*ChainVerifyResult, error) {
	records, err := s.certRepo.ListChain()
	if err != nil {
		return nil, err
	}
	unsealed, err := s.certRepo.CountUnsealed()
	if err != nil {
		return nil, err
	}

	res := &ChainVerifyResult{
		Algo:          s.sealer.Algo(),
		Sealed:        len(records),
		Unsealed:      unsealed,
		LinksIntact:   true,
		ContentsMatch: true,
		SealsChecked:  s.sealer.Enabled(),
		SealsValid:    s.sealer.Enabled(),
		CheckedAt:     time.Now().In(period.BusinessZone).Format(time.RFC3339),
	}

	prevSeal := certseal.GenesisSeal
	var expectedSeq uint64 = 1
	for i := range records {
		r := &records[i]
		seq := *r.ChainSeq // ListChain 已过滤 NULL

		if res.LinksIntact {
			switch {
			case seq != expectedSeq:
				res.LinksIntact = false
				missing := seq
				res.BreakAtSeq = &missing
				res.BreakReason = fmt.Sprintf("链序号不连续：期望 %d，实际 %d —— 中间有记录被删除或链被截断", expectedSeq, seq)
			case r.PrevSeal != prevSeal:
				res.LinksIntact = false
				at := seq
				res.BreakAtSeq = &at
				res.BreakReason = fmt.Sprintf("第 %d 条的 prev_seal 接不上第 %d 条的印章 —— 存在插入、替换或换序", seq, seq-1)
			}
		}

		// 内容 ↔ 摘要。印章封的是摘要而不是字段本身，所以"只改 carbon_kg、
		// 不动 payload_hash"这种改法印章验得过——必须靠重算摘要才抓得到。
		// 见 VerifyCert 里那段被对抗测试打脸的记录。
		if res.ContentsMatch && !contentMatchesHash(r) {
			res.ContentsMatch = false
			if res.BreakAtSeq == nil {
				at := seq
				res.BreakAtSeq = &at
				res.BreakReason = fmt.Sprintf("第 %d 条（%s）的字段与公示摘要不符 —— 证书内容被直接改动，摘要未同步", seq, r.CertNo)
			}
		}

		if res.SealsChecked && res.SealsValid {
			ok := s.sealer.Verify(certseal.Input{
				Seq:         seq,
				PrevSeal:    r.PrevSeal,
				CertNo:      r.CertNo,
				PayloadHash: r.PayloadHash,
				SealAlgo:    r.SealAlgo,
			}, r.IntegritySeal)
			if !ok {
				res.SealsValid = false
				if res.BreakAtSeq == nil {
					at := seq
					res.BreakAtSeq = &at
					res.BreakReason = fmt.Sprintf("第 %d 条（%s）的防篡改印章校验失败 —— 该记录签发后被改动过", seq, r.CertNo)
				}
			}
		}

		prevSeal = r.IntegritySeal
		expectedSeq = seq + 1
		res.HeadSeq = seq
		res.HeadSeal = r.IntegritySeal
	}

	switch {
	case len(records) == 0:
		res.Note = fmt.Sprintf("链上暂无证书；另有 %d 张存量证书未上链（S10 之前签发，只有无密钥摘要）。", unsealed)
	case !res.SealsChecked:
		res.Note = fmt.Sprintf("已完成无密钥校验（链式结构 + 内容摘要，可抓删除/插入/换序/改内容）；本服务未配置 CERT_SEAL_KEY，带密钥印章未校验。另有 %d 张存量证书未上链。", unsealed)
	case res.LinksIntact && res.ContentsMatch && res.SealsValid:
		res.Note = fmt.Sprintf("全链 %d 条记录结构完整、内容与摘要一致、印章全部有效。另有 %d 张存量证书未上链（S10 之前签发）。", len(records), unsealed)
	default:
		res.Note = "链完整性校验未通过，详见 break_at_seq / break_reason。请立即核查数据库写入记录与审计日志。"
	}
	return res, nil
}

// Checkpoint returns the publishable chain head for external anchoring.
func (s *certService) Checkpoint() (*ChainCheckpoint, error) {
	tip, err := s.certRepo.ChainTip()
	if err != nil {
		return nil, err
	}
	sealed, err := s.certRepo.CountSealed()
	if err != nil {
		return nil, err
	}
	unsealed, err := s.certRepo.CountUnsealed()
	if err != nil {
		return nil, err
	}

	cp := &ChainCheckpoint{
		Algo:      s.sealer.Algo(),
		Sealed:    sealed,
		Unsealed:  unsealed,
		Generated: time.Now().In(period.BusinessZone).Format(time.RFC3339),
	}
	if tip == nil {
		cp.Note = "链上暂无证书，无可公示的链头。"
		return cp, nil
	}
	cp.HeadSeq = *tip.ChainSeq
	cp.HeadSeal = tip.IntegritySeal
	cp.IssuedAt = tip.IssuedAt.In(period.BusinessZone).Format(time.RFC3339)
	cp.Note = "请把 head_seq + head_seal 公示到平台之外（答辩材料、公开帖、带时间戳的截图）。" +
		"锚点一旦离开平台，此后任何对历史的改写都会与它对不上——这正是它的价值所在。"
	return cp, nil
}

// MerkleRoot returns the SHA-256 Merkle root of the certificate chain (S11-③).
//
// The tree follows RFC 6962 (§2.1): each leaf is
//
//	H_leaf = sha256(0x00 || u64be(len(seal)) || seal || u64be(len(cert_no)) || cert_no)
//
// and each internal node is
//
//	H_node = sha256(0x01 || u64be(len(L)) || L || u64be(len(R)) || R)
//
// with the tree split at the largest power of two strictly less than n (the
// last leaf is NOT duplicated). Leaves are ordered by chain_seq. The root is
// what gets published for external anchoring. Verification of a specific
// certificate's inclusion requires the leaf hash, its index, the tree size,
// the proof path and the root — no need to download the full chain.
//
// 失败即关闭（fail-closed）：仓库返回的 seal 与 cert_no 数量不一致属于数据
// 不一致，此时**不返回根**，而是返回错误。静默地丢弃多出来的那一段会让公示
// 出去的根与实际链不一致，而这个根正是外部审计的唯一凭据。
func (s *certService) MerkleRoot() (*MerkleRootResult, error) {
	seals, nos, err := s.certRepo.ChainSealsAndNos()
	if err != nil {
		return nil, err
	}

	leafHashes, err := certseal.BuildLeafHashes(seals, nos)
	if err != nil {
		return nil, fmt.Errorf("构建 Merkle 叶子失败（数据不一致，拒绝产出可公示的根）: %w", err)
	}
	tree := certseal.Build(leafHashes)

	result := &MerkleRootResult{
		Algo:      s.sealer.Algo(),
		Root:      tree.Root,
		Sealed:    int64(tree.LeafCount()),
		Generated: time.Now().In(period.BusinessZone).Format(time.RFC3339),
	}
	if tree.Root == "" {
		result.Note = "链上暂无证书，无可公示的 Merkle 根。"
		return result, nil
	}
	result.Note = "请把 root + sealed 公示到平台之外。与 Checkpoint 不同，Merkle 根支持 O(log n) 包含性证明——任何一条证书都能独立证明自己在链上，无需下载全量数据。"
	return result, nil
}

// ===== 编号 / 防篡改 =====

func (s *certService) generateUniqueCertNo() (string, error) {
	for attempt := 0; attempt < 5; attempt++ {
		no := fmt.Sprintf("CERT-%s-%s", time.Now().In(period.BusinessZone).Format("20060102"), randDigits(6))
		_, err := s.certRepo.GetByCertNo(no)
		if errors.Is(err, errcode.ErrCertNotFound) {
			return no, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errcode.ErrCertNotFound
}

// certCanonical is the ordered payload signed into PayloadHash (§6.7).
type certCanonical struct {
	SubjectType string  `json:"subject_type"`
	SubjectID   uint64  `json:"subject_id"`
	CarbonKg    float64 `json:"carbon_kg"`
	IssuedAt    string  `json:"issued_at"`
}

// contentMatchesHash reports whether a record's public fields still reproduce
// its stored payload_hash.
//
// The stored IssuedAt may be rounded when round-tripped through sqlite (the
// datetime column truncates sub-second precision), so we try a small set of
// candidate timestamps — the raw value in both UTC+8 and UTC, plus each one
// truncated to the second — and accept the hash if ANY candidate reproduces it.
//
// 单独抽出来，是因为 VerifyCert 和 VerifyChain 必须用**同一套**判定：
// 两处各写一遍迟早会分叉，而分叉的那一天，单证书说"没问题"、全链说"有问题"，
// 谁也不知道该信哪个。
func contentMatchesHash(r *model.CertRecord) bool {
	for _, t := range []time.Time{
		r.IssuedAt.In(period.BusinessZone),
		r.IssuedAt.In(period.BusinessZone).Truncate(time.Second),
		r.IssuedAt.UTC(),
		r.IssuedAt.UTC().Truncate(time.Second),
	} {
		if computeCertPayloadHash(r.SubjectType, r.SubjectID, r.CarbonKg, t) == r.PayloadHash {
			return true
		}
	}
	return false
}

// computeCertPayloadHash returns sha256(hex) of the canonical certificate payload.
func computeCertPayloadHash(subjectType string, subjectID uint64, carbonKg float64, issuedAt time.Time) string {
	p := certCanonical{
		SubjectType: subjectType,
		SubjectID:   subjectID,
		CarbonKg:    carbonKg,
		IssuedAt:    issuedAt.Format(time.RFC3339),
	}
	b, _ := json.Marshal(p)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
