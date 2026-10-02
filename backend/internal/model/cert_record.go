package model

import "time"

// CertRecord is a locally-persisted carbon-reduction certificate (FE-5 · R5/R6).
// It is NOT an on-chain record. See docs/R12-third-wave-ARCHITECTURE.md §2.1.2.
//
// # 两个摘要字段，两种担保，别混着读（S10）
//
//	payload_hash   —— 无密钥 sha256(证书公开字段)。回答"这张证书的内容与它公示的
//	                  摘要对得上吗"。**任何第三方都能独立重算**，拿着纸质证书就能
//	                  自己验一遍——这是它的用途，也正因如此它挡不住蓄意篡改：
//	                  能改库的人改完数据重算一遍摘要即可。
//	integrity_seal —— HMAC-SHA256(服务端密钥)，且把上一条记录的印章吃进来。
//	                  回答"这一行是平台签发的吗、台账自签发以来被动过吗"。
//	                  **故意不可被第三方复现**，没有密钥就伪造不出来。
//
// 原注释把 payload_hash 称作"防篡改"，那是一个 overclaim：它只能发现意外损坏。
// 真正的防篡改由 integrity_seal + 链接构成，见 pkg/certseal 的包注释。
type CertRecord struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	CertNo      string    `gorm:"column:cert_no;type:varchar(32);not null;uniqueIndex" json:"cert_no"` // CERT-{YYYYMMDD}-{rand6}
	SubjectType string    `gorm:"column:subject_type;type:varchar(16);not null" json:"subject_type"`   // USER / TEAM
	SubjectID   uint64    `gorm:"column:subject_id;type:bigint unsigned;not null;index" json:"subject_id"`
	SubjectName string    `gorm:"column:subject_name;type:varchar(100);not null;default:''" json:"subject_name"`
	CarbonKg    float64   `gorm:"column:carbon_kg;type:decimal(10,2);not null;default:0" json:"carbon_kg"`
	SourceRef   string    `gorm:"column:source_ref;type:varchar(255);default:''" json:"source_ref"`  // 关联存证引用(摘要)
	PayloadHash string    `gorm:"column:payload_hash;type:varchar(66);not null" json:"payload_hash"` // 无密钥 sha256：公开可复现
	VerifyUrl   string    `gorm:"column:verify_url;type:varchar(255);not null" json:"verify_url"`
	IssuedBy    uint64    `gorm:"column:issued_by;type:bigint unsigned" json:"issued_by"`
	IssuedAt    time.Time `gorm:"column:issued_at;not null" json:"issued_at"`

	// ── S10 防篡改印章与哈希链 ──────────────────────────────────────────────
	//
	// ChainSeq 的唯一索引不只是去重，它是**并发追加的正确性保障**：两笔签发同时
	// 读到同一个链尾，各自算出 seq=N+1，唯一索引让后到的那笔插入失败并重试，
	// 从而不会分叉出两条 seq 相同、prev_seal 相同的支链。
	// （同一类竞态在 S9 的库存计数器上刚踩过，这里从设计阶段就堵住。）
	//
	// 为什么是可空指针而不是默认 0：S10 之前签发的存量证书不在链上。若给它们
	// 填 0，唯一索引会在**第二条存量记录**上直接炸——一个只在有历史数据的库上
	// 才复现的迁移事故。NULL 在 MySQL 与 SQLite 的唯一索引里都可重复出现，
	// 且语义正好对：NULL = "不在链上"，非 NULL = 链上位置。
	// 存量行如实上报 seal_algo=NONE，既不谎称受保护，也不被误判成已篡改。
	ChainSeq      *uint64 `gorm:"column:chain_seq;type:bigint unsigned;uniqueIndex:uk_cert_chain_seq" json:"chain_seq"`
	PrevSeal      string  `gorm:"column:prev_seal;type:varchar(64);not null;default:''" json:"prev_seal"`
	IntegritySeal string  `gorm:"column:integrity_seal;type:varchar(64);not null;default:''" json:"integrity_seal"`
	SealAlgo      string  `gorm:"column:seal_algo;type:varchar(32);not null;default:'NONE'" json:"seal_algo"`

	// ── S11-① 生产者认证独立印章链 ────────────────────────────────────────
	//
	// 为什么不用上面的 chain_seq 而另起一列：carbon 证书与生产者认证是两种不同
	// 语义的凭证，却共用同一张 cert_records 表（R12 CO-3 复用载体）。若让生产者
	// 记录也写 chain_seq，唯一索引 uk_cert_chain_seq（只覆盖 chain_seq 单列）会
	// 让"carbon seq=1"与"producer seq=1"直接冲突，且会把两种凭证搅进同一条链、
	// 混淆 CountSealed / VerifyChain 的口径。所以生产者走自己的
	// producer_chain_seq + 独立唯一索引 uk_producer_chain_seq，与 carbon 链完全
	// 隔离——S10 的 40 个测试零回归。
	//
	// 为什么生产者链不强制"邻条 prev_seal 互相咬合"：生产者凭证每组织仅一条、
	// 且会被原地重新认证（UpdateCert 幂等 upsert），而 carbon 链是只追加不改。
	// 若强制邻条咬合，原地重签会把下游记录的 prev_seal 全部顶掉。因此生产者链
	// 的防篡改由两道独立控制保证：① 每条记录的带密钥 integrity_seal（抓内容改动）；
	// ② producer_chain_seq 的连续性（缺口 = 有记录被删，seq 间隙检测即可发现）。
	// prev_seal 仍写入（签发时取上一条的印章，作为审计/透明线索），但校验不跨条
	// 强制邻位咬合，避免对"可变凭证"谎称一条它并不具备的不可变链性质。
	ProducerChainSeq *uint64 `gorm:"column:producer_chain_seq;type:bigint unsigned;uniqueIndex:uk_producer_chain_seq" json:"producer_chain_seq"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (CertRecord) TableName() string { return "cert_records" }

// Certificate subject-type constants.
const (
	CertSubjectUser = "USER"
	CertSubjectTeam = "TEAM"
	// R12 CO-3 溯源生产者认证：复用 CertRecord 作为防篡改凭证载体。
	//   - CertSubjectOrg      : 组织级认证（预留）
	//   - CertSubjectProducer : 生产者认证（subject_id = Organization.id，type∈{PROCESSING_SHOP,ENTERPRISE}）
	CertSubjectOrg      = "ORG"
	CertSubjectProducer = "PRODUCER"
)
