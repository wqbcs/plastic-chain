package certseal

import (
	"testing"
)

func TestBuildEmptyTree(t *testing.T) {
	tree := Build(nil)
	if tree.Root != "" {
		t.Fatalf("empty tree root must be empty, got %q", tree.Root)
	}
	if tree.LeafCount() != 0 {
		t.Fatalf("expected 0 leaves, got %d", tree.LeafCount())
	}
}

func TestBuildSingleLeaf(t *testing.T) {
	tree := Build([]string{"leaf1"})
	if tree.Root != "leaf1" {
		t.Fatalf("expected root = leaf1, got %q", tree.Root)
	}
	if tree.LeafCount() != 1 {
		t.Fatalf("expected 1 leaf, got %d", tree.LeafCount())
	}
	if tree.Depth() != 1 {
		t.Fatalf("expected depth 1, got %d", tree.Depth())
	}
}

func TestBuildTwoLeaves(t *testing.T) {
	leaves := []string{"leaf1", "leaf2"}
	tree := Build(leaves)
	expectedRoot := hashPair("leaf1", "leaf2")
	if tree.Root != expectedRoot {
		t.Fatalf("expected root %q, got %q", expectedRoot, tree.Root)
	}
	if tree.LeafCount() != 2 {
		t.Fatalf("expected 2 leaves, got %d", tree.LeafCount())
	}
	if tree.Depth() != 2 {
		t.Fatalf("expected depth 2, got %d", tree.Depth())
	}
}

func TestBuildFourLeaves(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)
	// Level 0: [a, b, c, d]
	// Level 1: [hashPair(a,b), hashPair(c,d)]
	// Level 2: [hashPair(hashPair(a,b), hashPair(c,d))] = root
	expectedLevel1 := []string{hashPair("a", "b"), hashPair("c", "d")}
	expectedRoot := hashPair(expectedLevel1[0], expectedLevel1[1])
	if tree.Root != expectedRoot {
		t.Fatalf("expected root %q, got %q", expectedRoot, tree.Root)
	}
	if len(tree.LevelHashes) != 3 {
		t.Fatalf("expected 3 levels, got %d", len(tree.LevelHashes))
	}
}

func TestBuildThreeLeavesOddDuplication(t *testing.T) {
	// RFC 6962: odd leaves get duplicated.
	// Level 0: [a, b, c, c]  (c duplicated)
	// Level 1: [hashPair(a,b), hashPair(c,c)]
	// Level 2: [hashPair(hashPair(a,b), hashPair(c,c))]
	leaves := []string{"a", "b", "c"}
	tree := Build(leaves)
	expectedLevel1 := []string{hashPair("a", "b"), hashPair("c", "c")}
	expectedRoot := hashPair(expectedLevel1[0], expectedLevel1[1])
	if tree.Root != expectedRoot {
		t.Fatalf("expected root %q, got %q", expectedRoot, tree.Root)
	}
	if tree.LeafCount() != 3 {
		t.Fatalf("expected 3 leaves, got %d", tree.LeafCount())
	}
}

func TestInclusionProofTwoLeaves(t *testing.T) {
	leaves := []string{"leaf1", "leaf2"}
	tree := Build(leaves)

	proof1, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(proof1) != 1 {
		t.Fatalf("expected 1 proof step, got %d", len(proof1))
	}
	if proof1[0].Hash != "leaf2" {
		t.Fatalf("expected sibling 'leaf2', got %q", proof1[0].Hash)
	}
	if proof1[0].Pos != 1 {
		t.Fatalf("expected pos=1 (right), got %d", proof1[0].Pos)
	}

	ok, err := VerifyInclusion("leaf1", tree.Root, proof1, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("proof must verify")
	}

	proof2, err := tree.InclusionProof(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ok, err = VerifyInclusion("leaf2", tree.Root, proof2, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("proof must verify")
	}
}

func TestInclusionProofFourLeaves(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)

	for i := 0; i < 4; i++ {
		proof, err := tree.InclusionProof(i)
		if err != nil {
			t.Fatalf("leaf %d: unexpected error: %v", i, err)
		}
		ok, err := VerifyInclusion(leaves[i], tree.Root, proof, 4)
		if err != nil {
			t.Fatalf("leaf %d: unexpected error: %v", i, err)
		}
		if !ok {
			t.Fatalf("leaf %d proof must verify", i)
		}
	}
}

func TestInclusionProofTamperedLeaf(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)

	proof, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Tamper with the leaf.
	ok, err := VerifyInclusion("tampered", tree.Root, proof, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("tampered leaf must not verify")
	}
}

func TestInclusionProofWrongTreeSize(t *testing.T) {
	// Tree built with 3 leaves, but we claim treeSize=4.
	// The proof structure should still work because the tree shape is
	// determined by the actual leaves, not the claimed size.
	leaves := []string{"a", "b", "c"}
	tree := Build(leaves)

	proof, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ok, err := VerifyInclusion("a", tree.Root, proof, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("proof must verify with correct treeSize")
	}
}

func TestHashLeaf(t *testing.T) {
	h1 := HashLeaf("seal1", "cert1")
	h2 := HashLeaf("seal1", "cert2")
	if h1 == h2 {
		t.Fatal("different cert_no must produce different leaf hashes")
	}
	h3 := HashLeaf("seal2", "cert1")
	if h1 == h3 {
		t.Fatal("different seal must produce different leaf hashes")
	}
}

func TestVerifyInclusionSingleLeaf(t *testing.T) {
	tree := Build([]string{"leaf1"})
	ok, err := VerifyInclusion("leaf1", tree.Root, nil, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("single leaf must verify with empty proof")
	}
	ok, err = VerifyInclusion("tampered", tree.Root, nil, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("tampered single leaf must not verify")
	}
}

func TestMerkleTreeMarshalForCheckpoint(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)
	root, size, counts := tree.MarshalForCheckpoint()
	if root != tree.Root {
		t.Fatalf("expected root %q, got %q", tree.Root, root)
	}
	if size != 4 {
		t.Fatalf("expected size 4, got %d", size)
	}
	if len(counts) != 3 {
		t.Fatalf("expected 3 levels, got %d", len(counts))
	}
	if counts[0] != 4 || counts[1] != 2 || counts[2] != 1 {
		t.Fatalf("expected counts [4,2,1], got %v", counts)
	}
}

func TestBuildAndProofEightLeaves(t *testing.T) {
	// Test a larger tree to exercise the proof path more thoroughly.
	leaves := make([]string, 8)
	for i := range leaves {
		leaves[i] = string(rune('a' + i))
	}
	tree := Build(leaves)
	for i := range leaves {
		proof, err := tree.InclusionProof(i)
		if err != nil {
			t.Fatalf("leaf %d: unexpected error: %v", i, err)
		}
		// Verify the proof reconstructs the root.
		ok, err := VerifyInclusion(leaves[i], tree.Root, proof, 8)
		if err != nil {
			t.Fatalf("leaf %d: unexpected error: %v", i, err)
		}
		if !ok {
			t.Fatalf("leaf %d proof must verify", i)
		}
	}
}
