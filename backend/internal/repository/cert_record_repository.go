package repository

import (
	"errors"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// CertRecordRepository owns CertRecord persistence (R12 第三波 FE-5).
type CertRecordRepository struct {
	*BaseRepository
}

// NewCertRecordRepository builds a CertRecordRepository.
func NewCertRecordRepository(db *gorm.DB) *CertRecordRepository {
	return &CertRecordRepository{NewBaseRepository(db)}
}

// Create persists a new certificate record. The unique cert_no index guards
// against duplicate issuance races at the DB layer.
func (r *CertRecordRepository) Create(c *model.CertRecord) error {
	return r.db.Create(c).Error
}

// GetByCertNo returns the certificate with the given cert_no, or errcode.ErrCertNotFound.
func (r *CertRecordRepository) GetByCertNo(no string) (*model.CertRecord, error) {
	var c model.CertRecord
	if err := r.db.Where("cert_no = ?", no).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrCertNotFound
		}
		return nil, err
	}
	return &c, nil
}

// ListBySubject returns all certificates for a subject (type + id), newest first.
func (r *CertRecordRepository) ListBySubject(t string, id uint64) ([]model.CertRecord, error) {
	var certs []model.CertRecord
	err := r.db.Where("subject_type = ? AND subject_id = ?", t, id).
		Order("issued_at DESC, id DESC").
		Find(&certs).Error
	return certs, err
}

// LatestBySubject returns the most recent certificate for a subject, or nil (no error)
// when none exists.
func (r *CertRecordRepository) LatestBySubject(t string, id uint64) (*model.CertRecord, error) {
	var c model.CertRecord
	err := r.db.Where("subject_type = ? AND subject_id = ?", t, id).
		Order("issued_at DESC, id DESC").
		First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// CountByDateRange returns the number of certificates issued within [start, end].
// Used by the competition evidence-package export (SP-6).
func (r *CertRecordRepository) CountByDateRange(start, end time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.CertRecord{}).
		Where("issued_at >= ? AND issued_at <= ?", start, end).
		Count(&count).Error
	return count, err
}

// ── S10 防篡改哈希链 ────────────────────────────────────────────────────────

// ChainTip returns the highest-sequence sealed certificate, or (nil, nil) when
// the chain is still empty (no certificate has ever been sealed).
//
// 只看 chain_seq 非 NULL 的行：存量未上链证书不参与，否则链的起点会被
// 一条 S10 之前的旧记录顶掉。
func (r *CertRecordRepository) ChainTip() (*model.CertRecord, error) {
	var c model.CertRecord
	err := r.db.Where("chain_seq IS NOT NULL").
		Order("chain_seq DESC").
		First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// ListChain returns every sealed certificate in ascending chain order.
//
// 刻意不分页：链的校验必须看全量——分页校验只能证明"这一页内部自洽"，
// 而攻击者删掉的那条恰好可能落在页缝里。证书量级是百级，全量读取代价可接受；
// 等到量级真的上来了，正确的演进是 Merkle 树 + 包含性证明（RFC 6962），
// 而不是把校验偷偷改成抽样。
func (r *CertRecordRepository) ListChain() ([]model.CertRecord, error) {
	var certs []model.CertRecord
	err := r.db.Where("chain_seq IS NOT NULL").
		Order("chain_seq ASC").
		Find(&certs).Error
	return certs, err
}

// ChainSealsAndNos returns (seals, certNos) in chain_seq order.
// Used by the Merkle tree endpoint to build leaf hashes without loading
// every column. Same filter as ListChain (chain_seq IS NOT NULL).
func (r *CertRecordRepository) ChainSealsAndNos() ([]string, []string, error) {
	type row struct {
		IntegritySeal string
		CertNo        string
	}
	var rows []row
	err := r.db.Model(&model.CertRecord{}).
		Select("integrity_seal, cert_no").
		Where("chain_seq IS NOT NULL").
		Order("chain_seq ASC").
		Find(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	seals := make([]string, len(rows))
	nos := make([]string, len(rows))
	for i, row := range rows {
		seals[i] = row.IntegritySeal
		nos[i] = row.CertNo
	}
	return seals, nos, nil
}

// CountUnsealed returns how many certificates carry no chain position.
//
// 这个数字必须对外可见：一份"全链完好"的报告，如果同时有 300 张证书压根不在
// 链上，那句"完好"就是误导。把未上链的数量摆出来，读者自己能判断覆盖面。
func (r *CertRecordRepository) CountUnsealed() (int64, error) {
	var n int64
	err := r.db.Model(&model.CertRecord{}).Where("chain_seq IS NULL").Count(&n).Error
	return n, err
}

// CountSealed returns how many certificates sit on the tamper-evidence chain.
//
// 与 len(ListChain()) 分开提供：checkpoint 端点只需要一个数字，没必要为此把
// 整条链读进内存。两者口径必须一致（同一个 chain_seq IS NOT NULL 条件），
// 否则"链头 seq=120 但 sealed=118"这种自相矛盾的输出会先把读者搞糊涂。
func (r *CertRecordRepository) CountSealed() (int64, error) {
	var n int64
	err := r.db.Model(&model.CertRecord{}).Where("chain_seq IS NOT NULL").Count(&n).Error
	return n, err
}

// IsDuplicateChainSeq reports whether err is a unique-constraint violation on
// the chain sequence — i.e. a concurrent issuance won the race for this slot.
//
// 为什么用字符串匹配而不是驱动错误码：本项目在 MySQL 上跑生产、在纯 Go SQLite
// 上跑测试，两者的错误类型完全不同（*mysql.MySQLError vs sqlite 的字符串错误）。
// 为一个"重试一次就好"的判断去引入两个驱动的具体依赖并不划算。
//
// 关键安全性质：**判断错了也不会静默出错**。误判为冲突 → 多重试一轮，仍失败就
// 报错返回；误判为非冲突 → 错误照常向上冒。这个函数只影响重试次数，
// 不影响正确性——所以这里可以接受一个不精确的启发式，而计数器的原子性不行。
func IsDuplicateChainSeq(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "chain_seq") && !strings.Contains(msg, "uk_cert_chain_seq") {
		return false
	}
	return strings.Contains(msg, "duplicate") || // MySQL: Duplicate entry
		strings.Contains(msg, "unique") // SQLite: UNIQUE constraint failed
}

// ── S11-① 生产者认证独立印章链（与 S10 carbon 链完全隔离）────────────────────
//
// 下列方法全部显式带 subject_type=PRODUCER 过滤，避免与 carbon 链的
// chain_seq 唯一索引发冲突，也不污染 S10 的 ChainTip/ListChain/Count* 口径。

// ProducerChainTip returns the highest-sequence sealed producer certificate, or
// (nil, nil) when no producer certificate has been sealed yet.
func (r *CertRecordRepository) ProducerChainTip() (*model.CertRecord, error) {
	var c model.CertRecord
	err := r.db.Where("subject_type = ? AND producer_chain_seq IS NOT NULL", model.CertSubjectProducer).
		Order("producer_chain_seq DESC").
		First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// ProducerListChain returns every sealed producer certificate in ascending
// producer-chain order. Same "no pagination" rationale as ListChain (§S10):
// tamper verification must see the whole log, not a sample.
func (r *CertRecordRepository) ProducerListChain() ([]model.CertRecord, error) {
	var certs []model.CertRecord
	err := r.db.Where("subject_type = ? AND producer_chain_seq IS NOT NULL", model.CertSubjectProducer).
		Order("producer_chain_seq ASC").
		Find(&certs).Error
	return certs, err
}

// ProducerCountUnsealed returns how many producer certificates carry no chain
// position (sealed path off, or legacy pre-S11 records).
func (r *CertRecordRepository) ProducerCountUnsealed() (int64, error) {
	var n int64
	err := r.db.Model(&model.CertRecord{}).
		Where("subject_type = ? AND producer_chain_seq IS NULL", model.CertSubjectProducer).
		Count(&n).Error
	return n, err
}

// ProducerCountSealed returns how many producer certificates sit on the
// tamper-evidence chain. Same "count == len(ListChain)" invariant as S10:
// both use the identical subject_type=PRODUCER AND producer_chain_seq IS NOT NULL
// predicate so the checkpoint never reports a self-contradictory head.
func (r *CertRecordRepository) ProducerCountSealed() (int64, error) {
	var n int64
	err := r.db.Model(&model.CertRecord{}).
		Where("subject_type = ? AND producer_chain_seq IS NOT NULL", model.CertSubjectProducer).
		Count(&n).Error
	return n, err
}

// ListByDateRange returns certificates issued within [start, end], paginated and
// ordered newest-first. Used for the IP/qualification sheet of the evidence package.
func (r *CertRecordRepository) ListByDateRange(start, end time.Time, page, pageSize int) ([]model.CertRecord, int64, error) {
	var certs []model.CertRecord
	var total int64
	r.db.Model(&model.CertRecord{}).
		Where("issued_at >= ? AND issued_at <= ?", start, end).
		Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where("issued_at >= ? AND issued_at <= ?", start, end).
		Order("issued_at DESC, id DESC").
		Offset(offset).Limit(pageSize).
		Find(&certs).Error
	return certs, total, err
}
