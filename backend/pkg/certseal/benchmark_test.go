// Package certseal benchmarks the HMAC seal chain against realistic workloads.
// These benchmarks measure per-operation latency for seal and verify paths,
// which are the hottest critical paths in the DPP pipeline.
package certseal

import (
	"testing"
)

// BenchmarkSeal measures the latency of a single seal operation with a real key.
func BenchmarkSeal(b *testing.B) {
	sealer := New("benchmark-seal-key-that-is-32-chars!!")
	input := Input{PayloadHash: "aabbccdd00112233aabbccdd00112233aabbccdd00112233aabbccdd00112233"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = sealer.Seal(input)
	}
}

// BenchmarkVerify measures the latency of a single seal verification.
func BenchmarkVerify(b *testing.B) {
	sealer := New("benchmark-seal-key-that-is-32-chars!!")
	input := Input{PayloadHash: "aabbccdd00112233aabbccdd00112233aabbccdd00112233aabbccdd00112233"}
	sealed := sealer.Seal(input)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = sealer.Verify(input, sealed)
	}
}

// BenchmarkVerifyTampered measures verification cost when the seal is tampered.
func BenchmarkVerifyTampered(b *testing.B) {
	input := Input{PayloadHash: "aabbccdd00112233aabbccdd00112233aabbccdd00112233aabbccdd00112233"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sealer := New("benchmark-seal-key-that-is-32-chars!!")
		_ = sealer.Verify(input, "tampered-seal-value-not-real")
	}
}

// BenchmarkVerifyInclusion exercises the Merkle inclusion proof path.
func BenchmarkVerifyInclusion(b *testing.B) {
	// Build a Merkle tree of depth 4 (16 leaves).
	leafHashes := make([]string, 16)
	for i := range leafHashes {
		leafHashes[i] = "leaf-hash-0000000000000000000000000000000000000000000000000000000000000000"
	}
	tree := Build(leafHashes)
	// Pick leaf 7 and get its proof.
	proof, err := tree.InclusionProof(7)
	if err != nil {
		b.Fatalf("InclusionProof: %v", err)
	}
	// 层按"距根的距离"编号，故根在 LevelHashes[0]。
	root := ""
	if len(tree.LevelHashes) > 0 {
		root = tree.LevelHashes[0][0]
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = VerifyInclusion(leafHashes[7], root, proof, 7, 16)
	}
}
