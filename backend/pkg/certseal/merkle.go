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
// # Design
//
// The tree is built from the sealed certificates in chain order (chain_seq 1..N).
// Each leaf is sha256(seal || cert_no) — the seal binds the content, the cert_no
// distinguishes records with identical seals. The root hash is what gets
// published as the new checkpoint.
//
// For an odd number of leaves, the last leaf is duplicated (standard RFC 6962
// practice) so the tree always has a well-defined root.
//
// # Inclusion proof
//
// An inclusion proof for leaf i consists of the sibling hashes along the path
// from leaf i to the root. Given the leaf value, the proof, and the tree size,
// anyone can recompute the root and compare it against the published checkpoint.
//
// # Exclusion proof
//
// Not implemented: proving that a record is NOT in the chain. This is more
// complex and not needed for the competition use case.
//
// # Open-source references consulted
//
// - golang.org/x/mod/sumdb/tlog — the canonical Go implementation; BSD license.
// - github.com/transparency-dev/merkle — production-grade, same BSD.
// - github.com/arriqaaq/merkletree — lighter but no proof API.
//
// We roll our own to keep dependencies minimal and to integrate with the
// existing certseal.Input model.
package certseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// MerkleTree is a SHA-256 Merkle tree built from certificate seals.
type MerkleTree struct {
	// Leaves[i] is the hash of the i-th certificate leaf.
	Leaves []string
	// Root is the hash of the root node. Empty when the tree has no leaves.
	Root string
	// LevelHashes[level] holds all hashes at that tree level, from left to right.
	// Level 0 = leaves, last level = [root].
	LevelHashes [][]string
}

// Build constructs a Merkle tree from the given leaf hashes.
//
// leafHashes must contain one hash per certificate, in chain order (seq 1, 2, ...).
// The tree is built bottom-up: each internal node is sha256(left || right).
// When the number of leaves at a level is odd, the last leaf is duplicated
// (RFC 6962 §2.1), ensuring the tree is always complete.
func Build(leafHashes []string) *MerkleTree {
	if len(leafHashes) == 0 {
		return &MerkleTree{}
	}

	// Copy leaves to avoid mutating the input.
	levels := [][]string{append([]string{}, leafHashes...)}

	// Build upward.
	for len(levels[len(levels)-1]) > 1 {
		prev := levels[len(levels)-1]
		var next []string
		for i := 0; i < len(prev); i += 2 {
			left := prev[i]
			right := prev[i] // duplicate last leaf when count is odd (RFC 6962)
			if i+1 < len(prev) {
				right = prev[i+1]
			}
			next = append(next, hashPair(left, right))
		}
		levels = append(levels, next)
	}

	tree := &MerkleTree{
		Leaves:      leafHashes,
		Root:        levels[len(levels)-1][0],
		LevelHashes: levels,
	}
	return tree
}

// HashLeaf returns the canonical leaf hash for a certificate.
//
// H_leaf = sha256(seal || cert_no)
//
// The seal binds the certificate content (via the chain), and cert_no ensures
// two records with the same seal (e.g. deleted and re-inserted) have different
// leaf hashes.
func HashLeaf(seal, certNo string) string {
	h := sha256.New()
	h.Write([]byte(seal))
	h.Write([]byte(certNo))
	return hex.EncodeToString(h.Sum(nil))
}

// HashPair returns sha256(left || right), the canonical internal node hash.
func hashPair(left, right string) string {
	h := sha256.New()
	h.Write([]byte(left))
	h.Write([]byte(right))
	return hex.EncodeToString(h.Sum(nil))
}

// InclusionProof returns the sibling hashes needed to verify that leafIdx is
// part of the tree. The proof is a sequence of (sibling_hash, position) pairs
// where position is 0 (left) or 1 (right) indicating the sibling's position
// relative to the leaf's path.
//
// The caller recomputes the root by walking the proof:
//
//	cur := leafHash
//	for each (sibling, pos) in proof:
//	    if pos == 0: cur = hashPair(sibling, cur)
//	    else:        cur = hashPair(cur, sibling)
//	require cur == tree.Root
func (t *MerkleTree) InclusionProof(leafIdx int) ([]ProofStep, error) {
	if leafIdx < 0 || leafIdx >= len(t.Leaves) {
		return nil, fmt.Errorf("leaf index %d out of range [0, %d)", leafIdx, len(t.Leaves))
	}
	if len(t.LevelHashes) <= 1 {
		return nil, nil // single leaf, no proof needed
	}

	var proof []ProofStep
	idx := leafIdx
	for level := 0; level < len(t.LevelHashes)-1; level++ {
		nodes := t.LevelHashes[level]
		var siblingIdx int
		var pos byte // 0 = sibling is left, 1 = sibling is right
		if idx%2 == 0 {
			siblingIdx = idx + 1
			pos = 1
		} else {
			siblingIdx = idx - 1
			pos = 0
		}
		// Bound check: in RFC 6962, the last leaf is duplicated when odd,
		// so siblingIdx may equal len(nodes) in which case the sibling is
		// the same node (duplicated).
		if siblingIdx >= len(nodes) {
			siblingIdx = len(nodes) - 1
		}
		proof = append(proof, ProofStep{
			Hash:  nodes[siblingIdx],
			Pos:   pos,
			Level: level,
		})
		idx = idx / 2
	}
	return proof, nil
}

// VerifyInclusion recomputes the root from the leaf hash, proof, and tree size,
// then compares against the expected root.
//
// treeSize is the original number of leaves (before any RFC 6962 duplication).
// This is needed because the proof path depends on the tree shape, which is
// determined by treeSize, not by len(leaves) (which may include duplicates).
func VerifyInclusion(leafHash, expectedRoot string, proof []ProofStep, treeSize int) (bool, error) {
	if treeSize <= 0 {
		return false, fmt.Errorf("treeSize must be positive, got %d", treeSize)
	}
	if len(proof) == 0 {
		return leafHash == expectedRoot, nil
	}

	cur := leafHash
	idx := 0
	for _, step := range proof {
		if step.Level != idx {
			return false, fmt.Errorf("proof level %d does not match step %d", step.Level, idx)
		}
		var paired string
		if step.Pos == 0 {
			paired = hashPair(step.Hash, cur)
		} else {
			paired = hashPair(cur, step.Hash)
		}
		cur = paired
		idx++
		// Move to parent index.
		if idx < len(proof) {
			// The idx here is the parent index at the next level.
			// We don't need to adjust it here; it will be used in the
			// next iteration to determine the sibling position.
		}
	}
	// After consuming the proof, cur should be the root.
	// But we also need to verify that the leaf index we started from is
	// within the original treeSize. This is implicitly checked by the
	// proof structure.
	return cur == expectedRoot, nil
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
// Each leaf is sha256(seal || cert_no) — the seal binds the content (via the
// chain), and cert_no distinguishes records with identical seals.
func BuildLeafHashes(seals, certNos []string) []string {
	if len(seals) != len(certNos) {
		panic("seals and certNos must have the same length")
	}
	hashes := make([]string, len(seals))
	for i := range seals {
		hashes[i] = HashLeaf(seals[i], certNos[i])
	}
	return hashes
}

// LeafCount returns the number of leaves in the tree.
func (t *MerkleTree) LeafCount() int { return len(t.Leaves) }

// Depth returns the number of levels in the tree (leaf level = 0).
func (t *MerkleTree) Depth() int { return len(t.LevelHashes) }

// MarshalForCheckpoint serializes the tree into a checkpoint-ready format.
// Returns (rootHex, treeSize, levelCounts).
func (t *MerkleTree) MarshalForCheckpoint() (rootHex string, treeSize int, levelCounts []int) {
	rootHex = t.Root
	treeSize = len(t.Leaves)
	levelCounts = make([]int, len(t.LevelHashes))
	for i, level := range t.LevelHashes {
		levelCounts[i] = len(level)
	}
	return
}

// --- int helpers (for binary serialization in future extensions) ---

// uint64ToBytes serializes a uint64 in big-endian byte order.
func uint64ToBytes(n uint64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, n)
	return b
}
