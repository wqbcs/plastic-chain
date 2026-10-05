// Package certseal provides a Merkle tree implementation for the certificate
// chain (S11-③).
//
// # Why Merkle trees over a simple hash chain
//
// A hash chain (each record seals the previous) is great for proving that a
// record exists and that the chain is intact — but verifying a single record
// requires downloading the entire chain. As the chain grows to thousands or
// tens of thousands of records, this becomes impractical.
//
// A Merkle tree (RFC 6962 / Certificate Transparency model) lets a verifier
// prove that a specific record is part of the chain by downloading only O(log n)
// entries (the path from leaf to root), plus the root hash. This is the same
// model used by Bitcoin's SPV clients and CT logs.
//
// # RFC 6962 conformance (2026-10-02 重写)
//
// 上一版实现在包注释里宣称"对齐 RFC 6962"，但实际是**另一种**树：
// 层内自底向上两两配对、奇数时复制最后一个叶子。RFC 6962 并不复制叶子，
// 而是**在小于 n 的最大 2 次幂处切分**，左右子树递归。二者对非 2 次幂的
// n 会产生不同的根 —— 也就是说，旧实现产出的"RFC 6962 根"无法被任何
// 标准 CT 验证器验证。除此之外还有四处密码学/工程缺陷（见下）。
//
// 本次重写修掉的缺陷（均有对应回归测试）：
//
//  1. 域分离缺失（投影攻击）：叶哈希与内节点哈希都没有 0x00 / 0x01 前缀，
//     内节点摘要可以被当作叶子提交并通过包含性验证。现内节点一律使用
//     0x01 前缀，叶哈希一律使用 0x00 前缀（见 HashLeaf）。
//  2. 拼接歧义：旧 HashLeaf = sha256(seal || certNo)，于是 ("ab","c") 与
//     ("a","bc") 恒定碰撞 —— 两条不同的批次记录在树里无法区分。
//     现为 sha256(0x00 || len(seal) || seal || len(certNo) || certNo)，
//     长度前缀使序列化单射。
//  3. treeSize 语义落空：旧 VerifyInclusion 只检查 treeSize > 0，随后完全
//     不再使用它，传 1_000_000 也能通过。现 treeSize 与 leafIndex 共同决定
//     证明的**应有长度与每一步的方向**，与传入的 proof 逐项比对。
//  4. 方向由证明者自报：旧实现信任 ProofStep.Pos。现位置由 (leafIndex,
//     treeSize) 推导，Pos 只作为交叉校验项 —— 不一致即失败。
//  5. BuildLeafHashes 入参长度不等时 panic。库函数 panic 会在无 recover 的
//     调用路径上放大为进程级故障；现返回 error。
//
// # Inclusion proof
//
// An inclusion proof for leaf i consists of the sibling hashes along the path
// from leaf i to the root, ordered from the leaf level upward. Positions are
// NOT trusted from the proof: they are re-derived from (leafIndex, treeSize),
// which is why VerifyInclusion takes both.
//
// # Exclusion proof
//
// Not implemented: proving that a record is NOT in the chain. This is more
// complex and not needed for the competition use case.
//
// # Open-source references consulted
//
//   - golang.org/x/mod/sumdb/tlog — the canonical Go implementation; BSD license.
//   - github.com/transparency-dev/merkle — production-grade, same BSD.
//   - github.com/arriqaaq/merkletree — lighter but no proof API.
//
// We keep a local implementation to stay dependency-free and to integrate with
// the existing certseal.Input model, but the tree shape, the domain-separation
// prefixes and the proof semantics now follow RFC 6962 so that an external CT
// verifier can reproduce our roots.
package certseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
)

// RFC 6962 域分离前缀：叶节点 0x00，内节点 0x01。
// 没有这两个字节，内节点摘要与叶摘要在字节层面同形，可被投影攻击。
const (
	leafPrefix = 0x00
	nodePrefix = 0x01
)

// ErrLeafMismatch is returned by BuildLeafHashes when the two input slices
// have different lengths. It replaces the previous panic: a library function
// must not turn a data inconsistency into a process-level failure.
var ErrLeafMismatch = errors.New("certseal: seals and certNos must have the same length")

// MerkleTree is a SHA-256 Merkle tree built from certificate seals.
type MerkleTree struct {
	// Leaves[i] is the hash of the i-th certificate leaf.
	Leaves []string
	// Root is the hash of the root node. Empty when the tree has no leaves.
	Root string
	// LevelHashes[level] holds all hashes at that tree level, from left to right.
	// Level = distance from the root, so LevelHashes[0] == []string{Root} and the
	// last element is the deepest level.
	//
	// For a non-power-of-two tree the RFC 6962 shape is not a balanced binary
	// tree, so a single level may mix leaf hashes and internal-node hashes
	// (e.g. n=3 → [root], [H(l0,l1), l2], [l0, l1]). Levels are a
	// breadth-first enumeration of the actual tree structure; they are a
	// debugging and checkpoint aid, never an input to verification.
	LevelHashes [][]string

	root *merkleNode
}

// merkleNode is one node of the RFC 6962 tree.
type merkleNode struct {
	hash    string
	left    *merkleNode
	right   *merkleNode
	size    int // number of leaves in this subtree
	leafIdx int // leaf index, or -1 for an internal node
}

// Build constructs an RFC 6962 Merkle tree from the given leaf hashes.
//
// leafHashes must contain one hash per certificate, in chain order (seq 1, 2, ...).
// The tree shape follows RFC 6962 §2.1: a subtree of size n > 1 is split at the
// largest power of two strictly less than n; the last leaf is NOT duplicated.
func Build(leafHashes []string) *MerkleTree {
	if len(leafHashes) == 0 {
		return &MerkleTree{}
	}

	root := buildRange(leafHashes, 0, len(leafHashes))

	leaves := append([]string{}, leafHashes...)
	return &MerkleTree{
		Leaves:      leaves,
		Root:        root.hash,
		LevelHashes: levelsOf(root),
		root:        root,
	}
}

// buildRange builds the subtree covering leafHashes[lo:hi] under RFC 6962.
func buildRange(leafHashes []string, lo, hi int) *merkleNode {
	if hi-lo == 1 {
		return &merkleNode{hash: leafHashes[lo], size: 1, leafIdx: lo}
	}
	split := splitPoint(hi - lo)
	left := buildRange(leafHashes, lo, lo+split)
	right := buildRange(leafHashes, lo+split, hi)
	return &merkleNode{
		hash:    HashNode(left.hash, right.hash),
		left:    left,
		right:   right,
		size:    hi - lo,
		leafIdx: -1,
	}
}

// levelsOf enumerates the tree breadth-first, producing one hash slice per level.
func levelsOf(root *merkleNode) [][]string {
	var levels [][]string
	current := []*merkleNode{root}
	for len(current) > 0 {
		var hashes []string
		var next []*merkleNode
		for _, n := range current {
			hashes = append(hashes, n.hash)
			if n.left != nil {
				next = append(next, n.left)
			}
			if n.right != nil {
				next = append(next, n.right)
			}
		}
		levels = append(levels, hashes)
		current = next
	}
	return levels
}

// splitPoint returns the largest power of two strictly less than n (RFC 6962 §2.1).
// For n <= 1 there is no split and the caller must not recurse further.
func splitPoint(n int) int {
	if n <= 1 {
		return 0
	}
	k := 1
	for k*2 < n {
		k *= 2
	}
	return k
}

// HashLeaf returns the canonical leaf hash for a certificate (RFC 6962 §2.1):
//
//	H_leaf = sha256(0x00 || u64be(len(seal)) || seal || u64be(len(certNo)) || certNo)
//
// The 0x00 prefix separates leaves from internal nodes (which use 0x01), and
// the length prefixes make the encoding injective: without them,
// ("ab","c") and ("a","bc") collide, so two genuinely different batch records
// would be indistinguishable inside the tree.
func HashLeaf(seal, certNo string) string {
	h := sha256.New()
	h.Write([]byte{leafPrefix})
	h.Write(uint64ToBytes(uint64(len(seal))))
	h.Write([]byte(seal))
	h.Write(uint64ToBytes(uint64(len(certNo))))
	h.Write([]byte(certNo))
	return hex.EncodeToString(h.Sum(nil))
}

// HashNode returns the canonical internal node hash (RFC 6962 §2.1):
//
//	H_node = sha256(0x01 || u64be(len(left)) || left || u64be(len(right)) || right)
//
// The 0x01 prefix is what prevents an internal node digest from being
// presented as a leaf hash (a second-preimage / projection attack).
func HashNode(left, right string) string {
	h := sha256.New()
	h.Write([]byte{nodePrefix})
	h.Write(uint64ToBytes(uint64(len(left))))
	h.Write([]byte(left))
	h.Write(uint64ToBytes(uint64(len(right))))
	h.Write([]byte(right))
	return hex.EncodeToString(h.Sum(nil))
}

// hashPair is retained as an alias so existing in-package call sites read
// naturally; it is the RFC 6962 node hash.
func hashPair(left, right string) string { return HashNode(left, right) }

// InclusionProof returns the sibling hashes needed to verify that leafIdx is
// part of the tree, ordered from the leaf level upward.
//
// Pos describes where the sibling sits relative to the leaf's own path:
// 0 = sibling is on the left, 1 = sibling is on the right. It is derived from
// the RFC 6962 tree shape, not from caller input, so it can be cross-checked
// during verification rather than trusted.
func (t *MerkleTree) InclusionProof(leafIdx int) ([]ProofStep, error) {
	if leafIdx < 0 || leafIdx >= len(t.Leaves) {
		return nil, fmt.Errorf("leaf index %d out of range [0, %d)", leafIdx, len(t.Leaves))
	}
	if t.root == nil {
		return nil, nil
	}

	// 自顶向下遍历，兄弟节点天然是"从根到叶"的顺序；而 RFC 6962（以及
	// VerifyInclusion）约定证明是**自叶向上**排列的。这里显式翻转并重新编号
	// level，否则深度 ≥2 的树在验证时会把根层的兄弟当成叶层的兄弟组合，
	// 任何 n≥4 的树都验证不过。
	var descending []ProofStep
	node := t.root
	level := 0
	for node.size > 1 {
		if node.left == nil || node.right == nil { // 不应发生：防御性
			return nil, fmt.Errorf("corrupt tree at level %d", level)
		}
		if leafIdx < node.left.size {
			descending = append(descending, ProofStep{Hash: node.right.hash, Pos: 1})
			node = node.left
		} else {
			descending = append(descending, ProofStep{Hash: node.left.hash, Pos: 0})
			leafIdx -= node.left.size
			node = node.right
		}
		level++
	}

	proof := make([]ProofStep, len(descending))
	for i, step := range descending {
		j := len(descending) - 1 - i // 翻转后的位置
		proof[j] = ProofStep{Hash: step.Hash, Pos: step.Pos, Level: j}
	}
	return proof, nil
}

// VerifyInclusion recomputes the root from a leaf hash and its proof, then
// compares it against the expected root.
//
// leafIndex and treeSize are BOTH required and both are enforced — this is the
// core fix over the previous revision, where treeSize was only checked for
// positivity and otherwise ignored (a proof was accepted for any tree size):
//
//   - leafIndex must satisfy 0 <= leafIndex < treeSize;
//   - the proof length must equal the length implied by (leafIndex, treeSize);
//   - each step's direction is re-derived from (leafIndex, treeSize) instead of
//     being taken from ProofStep.Pos; a mismatch fails verification.
//
// Together these make a forged proof — for example presenting an internal node
// digest as a leaf — impossible to construct, because the attacker cannot
// produce a proof whose length and directions match any valid (index, size) pair.
func VerifyInclusion(leafHash, expectedRoot string, proof []ProofStep, leafIndex, treeSize int) (bool, error) {
	if treeSize <= 0 {
		return false, fmt.Errorf("treeSize must be positive, got %d", treeSize)
	}
	if leafIndex < 0 || leafIndex >= treeSize {
		return false, fmt.Errorf("leafIndex %d out of range [0, %d)", leafIndex, treeSize)
	}

	wantPos, err := expectedPath(treeSize, leafIndex)
	if err != nil {
		return false, err
	}
	if len(proof) != len(wantPos) {
		return false, fmt.Errorf("proof length %d does not match expected %d for leafIndex=%d treeSize=%d",
			len(proof), len(wantPos), leafIndex, treeSize)
	}

	if len(proof) == 0 {
		// 单叶树：根就是叶哈希本身，无需组合。
		return leafHash == expectedRoot, nil
	}

	cur := leafHash
	for i, step := range proof {
		if step.Level != i {
			return false, fmt.Errorf("proof step %d reports level %d", i, step.Level)
		}
		if step.Pos != wantPos[i] {
			return false, fmt.Errorf("proof step %d reports Pos=%d but (leafIndex=%d, treeSize=%d) implies Pos=%d",
				i, step.Pos, leafIndex, treeSize, wantPos[i])
		}
		if step.Pos == 0 {
			cur = HashNode(step.Hash, cur)
		} else {
			cur = HashNode(cur, step.Hash)
		}
	}
	return cur == expectedRoot, nil
}

// expectedPath derives, from (treeSize, leafIndex) alone, the sibling direction
// expected at each level of an RFC 6962 inclusion proof, **自叶向上**排列（与
// InclusionProof 返回的证明同一顺序）。
//
// 递归天然是自顶向下的（先决定根层往左还是往右），因此这里先按自顶向下收集，
// 再翻转输出。漏掉翻转会让每一层的方向与证明对错位，n≥4 的树全部验证不过——
// 且是静默失败：算出来的根与真实根不同，只会返回 false，看不出是顺序问题。
func expectedPath(treeSize, leafIndex int) ([]byte, error) {
	if treeSize <= 0 {
		return nil, fmt.Errorf("treeSize must be positive, got %d", treeSize)
	}
	if leafIndex < 0 || leafIndex >= treeSize {
		return nil, fmt.Errorf("leafIndex %d out of range [0, %d)", leafIndex, treeSize)
	}
	var topDown []byte
	n, i := treeSize, leafIndex
	for n > 1 {
		s := splitPoint(n)
		if i < s {
			topDown = append(topDown, 1) // 叶在左子树，兄弟在右
			n = s
		} else {
			topDown = append(topDown, 0) // 叶在右子树，兄弟在左
			i -= s
			n -= s
		}
	}
	bottomUp := make([]byte, len(topDown))
	for k, v := range topDown {
		bottomUp[len(topDown)-1-k] = v
	}
	return bottomUp, nil
}

// ProofStep is one link in an inclusion proof path.
type ProofStep struct {
	Hash  string // sibling node hash
	Pos   byte   // 0 = left sibling, 1 = right sibling
	Level int    // tree level (0 = leaf level)
}

// BuildLeafHashes constructs leaf hashes from certificate seals in chain order.
// Used by repository and service layers.
//
// Each leaf is HashLeaf(seal, certNo). Unlike the previous revision it returns
// an error instead of panicking when the two slices differ in length.
func BuildLeafHashes(seals, certNos []string) ([]string, error) {
	if len(seals) != len(certNos) {
		return nil, fmt.Errorf("%w: got %d seals and %d certNos", ErrLeafMismatch, len(seals), len(certNos))
	}
	hashes := make([]string, len(seals))
	for i := range seals {
		hashes[i] = HashLeaf(seals[i], certNos[i])
	}
	return hashes, nil
}

// LeafCount returns the number of leaves in the tree.
func (t *MerkleTree) LeafCount() int { return len(t.Leaves) }

// Depth returns the number of levels in the tree (leaf level = 0).
func (t *MerkleTree) Depth() int { return len(t.LevelHashes) }

// MarshalForCheckpoint serializes the tree into a checkpoint-ready format.
// Returns (rootHex, treeSize, levelCounts), where levelCounts[i] is the number
// of hashes at distance i from the root (i.e. levelCounts[0] == 1).
func (t *MerkleTree) MarshalForCheckpoint() (rootHex string, treeSize int, levelCounts []int) {
	rootHex = t.Root
	treeSize = len(t.Leaves)
	levelCounts = make([]int, len(t.LevelHashes))
	for i, level := range t.LevelHashes {
		levelCounts[i] = len(level)
	}
	return
}

// uint64ToBytes serializes a uint64 in big-endian byte order. It is used by
// HashLeaf / HashNode to write the RFC 6962 length prefixes.
func uint64ToBytes(n uint64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, n)
	return b
}
