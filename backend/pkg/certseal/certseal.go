// Package certseal implements the keyed integrity seal and hash chain that
// protect issued certificates (S10).
//
// # 为什么需要这个包：payload_hash 证明不了它声称的东西
//
// FE-5 给每张证书存了一个 payload_hash = sha256(证书公开字段)，注释写着"防篡改"。
// 但那个摘要**不含任何秘密**：算法是确定的、输入字段全部公开（open 校验端点自己
// 就把它们返回出去）。于是能写数据库的人——内鬼、被拿下的运维账号、一次 SQL 注入
// ——可以：
//
//	UPDATE cert_records SET carbon_kg = 99999 WHERE cert_no = '...';
//	UPDATE cert_records SET payload_hash = <重算的 sha256> WHERE cert_no = '...';
//
// 两条语句之后，校验端点照样返回 verified: true。**一个任何人都能重算的摘要，
// 对"任何人都可能改数据"这个威胁模型是零防护**，它只能发现磁盘位翻转这类意外损坏。
//
// 更微妙的是，仓库里有一个契约测试的注释明确写着 "anti-tamper contract"，
// 而它实际断言的是"第三方可以独立重算出同一个 payload_hash"。
// **公开可复现**与**防篡改**是同一个摘要的两个相反属性，一个字段给不了两样东西。
//
// # 解法：不是替换，是拆成两个各自诚实的字段
//
//	payload_hash   —— 无密钥 sha256。回答"这张证书的内容与它公示的摘要对得上吗"。
//	                  任何第三方拿着纸质证书就能自己算一遍。这个能力有价值，保留不动。
//	integrity_seal —— 本包。HMAC-SHA256(服务端密钥)。回答"这一行是平台签发的吗、
//	                  台账自签发以来被动过吗"。**故意不可被第三方复现**，那正是它的意义。
//
// # 两层防护各自挡什么
//
//	HMAC（密钥不在库里）  → 攻击者改了内容也伪造不出有效印章。挡"改"。
//	哈希链（prev_seal）   → 每条印章把上一条的印章吃进去。删一条、插一条、换顺序，
//	                        后续全部对不上，且没有密钥无法重算整条链。挡"删/插/换序"。
//
// 单用 HMAC 挡不住删除：每行独立可验，删掉一整行没有任何人会喊。
// 单用哈希链挡不住有写权限的攻击者：无密钥的链，他重算全链即可。两者必须一起上。
//
// # 开源调研（不重复造轮子）
//
//	Haber & Stornetta (1991) 时间戳链 —— 哈希链的原始论文，比特币的思想来源；
//	RFC 6962 Certificate Transparency / golang.org/x/mod/sumdb/tlog（BSD）——
//	    Merkle 树 + 签名树头。解决的是"不下载全量日志也能证明某条在里面"，
//	    我们几百条记录不需要包含性证明，引入 tile 存储纯属过度设计；
//	parallelhours/sealchain（AGPL-3.0）—— Go 的 JSONL 防篡改日志，设计对但
//	    许可有传染性，且自带文件存储；
//	janos/hashchain（BSD）—— 紧凑二进制追加日志，**纯哈希无密钥**，正是本包要修的洞；
//	Acra 审计日志 / syslog-ng secure-logging —— 生产级实践都用 HMAC-SHA256 而非裸哈希；
//	AWS QLDB GetDigest —— "对外公示链头摘要"的锚定模型，本项目的 checkpoint 端点照抄。
//
// **共同的不适配点：上述库全都自带存储**（JSONL 文件 / tile 目录 / 二进制段）。
// 本项目的证书是 GORM 表行。引入任何一个都等于双写数据库与日志文件，随即产生
// "两者不一致时哪个算数"的新问题——比现在严格更差。所以借设计，不借代码；
// 真正的密码学部分是标准库 crypto/hmac 的三行调用，本来也没有轮子可造。
package certseal

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// Algorithm identifiers persisted on each row and reported by the API.
//
// 算法名跟着数据一起存，是为了让**降级可见**：一行印章是在有密钥时打的、
// 还是在没配密钥的部署上签发的，读一眼 seal_algo 就知道，不用去猜当时的环境变量。
const (
	// AlgoHMACChainV1 = HMAC-SHA256 over a length-framed payload that includes
	// the previous record's seal.
	AlgoHMACChainV1 = "HMAC-SHA256-CHAIN-V1"
	// AlgoNone marks a record issued while no signing key was configured, and
	// every legacy row written before S10. It is NOT a failure — it is an
	// honest statement that this row carries no keyed guarantee.
	AlgoNone = "NONE"
)

// minCertSealKeyLen is the shortest key we will accept.
//
// 32 字节不是拍脑袋：HMAC-SHA256 的安全强度上限就是密钥熵，短密钥可离线暴力
// 破解，而一个能被破解的印章比没有印章更糟——它会让人相信一个假的保证。
const minCertSealKeyLen = 32

// GenesisSeal is the prev_seal of the first sealed record.
//
// 用一个显式常量而不是空串：空串是"没有值"，与"这里就是链的起点"是两件事。
// 混在一起的后果是——把第 2 条的 prev_seal 抹成空串，看起来就像一条新链的开头，
// 删除攻击伪装成了创世。给起点一个专有名字，这条伪装路径就被堵死了。
const GenesisSeal = "GENESIS"

// Sealer computes and verifies keyed integrity seals.
//
// A Sealer with an empty key is *disabled*, not broken: Seal returns "" and
// Algo returns AlgoNone. 这是刻意的优雅降级——本地开发和单元测试不该被迫配密钥，
// 但降级必须**说出来**（算法名落库 + API 返回 + 启动告警），而不是默默当作已保护。
//
// # Key rotation (S11-②)
//
// When a KeyManager is attached via SetKeyManager, Seal() automatically embeds
// the active key id into seal_algo (e.g. "HMAC-SHA256-CHAIN-V1/k2"). Verify()
// reads the key id back out and uses the matching key, so records signed with
// any version remain verifiable forever.
type Sealer struct {
	key       []byte // legacy single-key path (backward compatible)
	keyMgr    *KeyManager
	mgrActive bool // true when keyMgr is set; overrides the legacy path
}

// New builds a Sealer from the raw key material. An empty key yields a
// disabled Sealer.
//
// This constructor is the *legacy* single-key path. For key rotation, build a
// KeyManager first and then call sealer.SetKeyManager(mgr).
func New(key string) *Sealer {
	if key == "" {
		return &Sealer{}
	}
	return &Sealer{key: []byte(key)}
}

// SetKeyManager attaches a multi-key manager. When set, Seal() always uses the
// active key; Verify() dispatches to the key whose id matches the seal_algo.
func (s *Sealer) SetKeyManager(m *KeyManager) {
	s.keyMgr = m
	s.mgrActive = true
}

// Enabled reports whether a signing key is configured.
func (s *Sealer) Enabled() bool {
	if s.mgrActive {
		return s.keyMgr != nil && s.keyMgr.ActiveID() != ""
	}
	return len(s.key) > 0
}

// Algo returns the algorithm identifier to persist alongside a seal.
//
// With a KeyManager, the active key id is appended as a suffix (e.g.
// "HMAC-SHA256-CHAIN-V1/k2"). Without one, the bare algorithm name is returned
// for backward compatibility with existing records.
func (s *Sealer) Algo() string {
	if !s.Enabled() {
		return AlgoNone
	}
	if s.mgrActive {
		kid := s.keyMgr.ActiveID()
		if kid == "" {
			return AlgoHMACChainV1
		}
		return AlgoHMACChainV1 + "/" + kid
	}
	return AlgoHMACChainV1
}

// Input is everything bound into one seal.
//
// SealAlgo is the algorithm string stored on the CertRecord (e.g.
// "HMAC-SHA256-CHAIN-V1/k2"). It is used only by Verify to look up the
// signing key; Seal() determines the algo string from the Sealer itself.
type Input struct {
	Seq         uint64 // chain position, 1-based
	PrevSeal    string // previous record's seal, or GenesisSeal
	CertNo      string
	PayloadHash string // the public, unkeyed sha256 of the certificate body
	SealAlgo    string // full seal_algo value from the record (e.g. "HMAC-SHA256-CHAIN-V1/k2")
}

// Seal returns the hex-encoded HMAC for the input, or "" when disabled.
//
// With a KeyManager, the active key is chosen by default. When in legacy
// single-key mode (key set directly), that key is used.
//
// Note: Seal() always uses s.Algo() to determine the frame algo (which
// includes the active key id). The SealAlgo field on Input is IGNORED by
// Seal and is only read by Verify() to dispatch to the correct key.
func (s *Sealer) Seal(in Input) string {
	if !s.Enabled() {
		return ""
	}
	var key []byte
	var algo string
	if s.mgrActive {
		if v, ok := s.keyMgr.Key(s.keyMgr.ActiveID()); ok {
			key = []byte(v)
		} else {
			return ""
		}
		// Use the sealer's current algo — includes the active key id.
		algo = s.Algo()
	} else {
		key = s.key
		// Legacy mode: always the bare algorithm name.
		algo = AlgoHMACChainV1
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(frame(in, algo))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify reports whether want is the correct seal for in, using a
// constant-time comparison.
//
// 必须用 hmac.Equal 而不是 ==：字符串比较会在第一个不同的字节上提前返回，
// 攻击者可以按耗时逐字节把印章猜出来。这是 HMAC 校验最经典的一处翻车点，
// 而它的修法只是换一个函数名，没有任何借口不修。
//
// With a KeyManager, the key id is parsed out of the seal_algo string embedded
// in the Input. If the id cannot be resolved, Verify returns false (key not
// found ≠ tampered — the caller decides how to report).
func (s *Sealer) Verify(in Input, want string) bool {
	if !s.Enabled() {
		return false
	}
	if want == "" {
		return false // disabled sealer must never accept an empty seal
	}
	var key []byte
	var algo string
	if s.mgrActive {
		kid := parseKeyID(in.SealAlgo)
		if v, ok := s.keyMgr.Key(kid); ok {
			key = []byte(v)
		} else {
			// Key not found: the record was signed with a key we no longer
			// carry. Return false — not a tamper verdict, just a missing key.
			return false
		}
		// KeyManager mode: use the algo from the input (carries the key id
		// that was stamped when the record was sealed).
		algo = in.SealAlgo
	} else {
		key = s.key
		// Legacy mode: always frame with the bare algorithm name.
		algo = AlgoHMACChainV1
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(frame(in, algo))
	got := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(got), []byte(want))
}

// parseKeyID extracts the key id suffix from a seal_algo string.
// "HMAC-SHA256-CHAIN-V1/k2" → "k2"; "HMAC-SHA256-CHAIN-V1" → "k1" (legacy).
// Empty string → "k1" (the default legacy key).
func parseKeyID(algo string) string {
	if algo == "" || algo == AlgoNone {
		return "k1"
	}
	if idx := strings.Index(algo, "/"); idx >= 0 {
		return algo[idx+1:]
	}
	return "k1"
}

// frame serialises the input into an unambiguous byte string.
//
// # 为什么不能直接拼接
//
// 朴素做法 seq + prevSeal + certNo + payloadHash 会**撞车**：字段边界一旦丢失，
// ("ab", "c") 与 ("a", "bc") 拼出同一串字节，于是两组不同的输入共享一个印章。
// 攻击者可以借此把 A 证书的合法印章挪到 B 证书上——密钥一点没泄露，防护却没了。
//
// 每个字段前置 8 字节大端长度，边界就写死在字节流里，这类歧义整类消失。
// 头部再塞一个算法名做域分隔：v1 的印章永远无法被当作未来 v2 的印章重放。
//
// algo is the full seal_algo string (including key id suffix when present).
// It is framed as the first field so that a seal computed with k1 can never
// be replayed as a k2 seal and vice versa — the key id is cryptographically
// bound into every HMAC, not just advertised in metadata.
func frame(in Input, algo string) []byte {
	buf := make([]byte, 0, 128)
	buf = appendField(buf, []byte(algo))
	var seq [8]byte
	binary.BigEndian.PutUint64(seq[:], in.Seq)
	buf = appendField(buf, seq[:])
	buf = appendField(buf, []byte(in.PrevSeal))
	buf = appendField(buf, []byte(in.CertNo))
	buf = appendField(buf, []byte(in.PayloadHash))
	return buf
}

func appendField(dst, field []byte) []byte {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(field)))
	dst = append(dst, n[:]...)
	return append(dst, field...)
}
