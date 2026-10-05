package certseal

// 本文件是 Merkle 树的**语义契约**测试。
//
// 2026-10-02 RFC 6962 重写后，旧 merkle_test.go 里有两处断言编码的是"修复前"
// 的语义，必须改写而不是迁就：
//
//   - TestBuildThreeLeavesOddDuplication：旧实现"奇数复制末叶"。RFC 6962 并不
//     复制叶子，而是在小于 n 的最大 2 次幂处切分。保留这条测试等于把错误形状
//     钉死为规范。
//   - TestInclusionProofWrongTreeSize：旧注释写着"证明结构仍然成立，因为树的
//     形状由真实叶子决定，与声明的 size 无关"。这句话正是被修复的缺陷本身 ——
//     treeSize 必须参与验证。
//
// 二者均已转为正向断言，编号保留以便追溯。

import (
	"fmt"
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
		t.Fatalf("expected 1 leaves, got %d", tree.LeafCount())
	}
	if tree.Depth() != 1 {
		t.Fatalf("expected depth 1, got %d", tree.Depth())
	}
}

func TestBuildTwoLeaves(t *testing.T) {
	leaves := []string{"leaf1", "leaf2"}
	tree := Build(leaves)
	expectedRoot := HashNode("leaf1", "leaf2")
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
	// 层按"距根的距离"编号：
	//   Level 0: [HashNode(HashNode(a,b), HashNode(c,d))]  = root
	//   Level 1: [HashNode(a,b), HashNode(c,d)]
	//   Level 2: [a, b, c, d]
	expectedLevel1 := []string{HashNode("a", "b"), HashNode("c", "d")}
	expectedRoot := HashNode(expectedLevel1[0], expectedLevel1[1])
	if tree.Root != expectedRoot {
		t.Fatalf("expected root %q, got %q", expectedRoot, tree.Root)
	}
	if len(tree.LevelHashes) != 3 {
		t.Fatalf("expected 3 levels, got %d", len(tree.LevelHashes))
	}
	if len(tree.LevelHashes[0]) != 1 || tree.LevelHashes[0][0] != tree.Root {
		t.Fatalf("LevelHashes[0] 必须是 [root]，实际 %v", tree.LevelHashes[0])
	}
	if len(tree.LevelHashes[2]) != 4 {
		t.Fatalf("最深层必须是 4 个叶子，实际 %v", tree.LevelHashes[2])
	}
}

// TestBuildThreeLeavesRFC6962Split 形状自证：n=3 在小于 3 的最大 2 次幂（2）
// 处切分，左子树 2 叶、右子树 1 叶，**末叶不复制**。
func TestBuildThreeLeavesRFC6962Split(t *testing.T) {
	leaves := []string{"a", "b", "c"}
	tree := Build(leaves)
	want := HashNode(HashNode("a", "b"), "c")
	if tree.Root != want {
		t.Fatalf("expected RFC 6962 root %q, got %q", want, tree.Root)
	}
	if tree.LeafCount() != 3 {
		t.Fatalf("expected 3 leaves, got %d", tree.LeafCount())
	}
	// 旧"复制末叶"语义会得到 H(H(a,b), H(c,c))，必须不相等。
	legacy := HashNode(HashNode("a", "b"), HashNode("c", "c"))
	if tree.Root == legacy {
		t.Fatal("仍在复制末叶：那是另一种树，外部 CT 验证器无法复现该根")
	}
}

// TestBuildFiveLeavesRFC6962Split n=5 在 4 处切分：左 4 叶、右 1 叶。
func TestBuildFiveLeavesRFC6962Split(t *testing.T) {
	l := []string{"a", "b", "c", "d", "e"}
	tree := Build(l)
	want := HashNode(HashNode(HashNode("a", "b"), HashNode("c", "d")), "e")
	if tree.Root != want {
		t.Fatalf("expected root %q, got %q", want, tree.Root)
	}
	for i := range l {
		proof, err := tree.InclusionProof(i)
		if err != nil {
			t.Fatalf("leaf %d: %v", i, err)
		}
		ok, err := VerifyInclusion(l[i], tree.Root, proof, i, len(l))
		if err != nil || !ok {
			t.Fatalf("leaf %d 往返失败：ok=%v err=%v", i, ok, err)
		}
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

	ok, err := VerifyInclusion("leaf1", tree.Root, proof1, 0, 2)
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
	ok, err = VerifyInclusion("leaf2", tree.Root, proof2, 1, 2)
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
		ok, err := VerifyInclusion(leaves[i], tree.Root, proof, i, 4)
		if err != nil {
			t.Fatalf("leaf %d: unexpected error: %v", i, err)
		}
		if !ok {
			t.Fatalf("leaf %d proof must verify", i)
		}
	}
}

func TestInclusionProofIsOrderedLeafUpward(t *testing.T) {
	// 证明顺序约定：自叶向上。第 0 步必须是叶层的直接兄弟，最后一步才涉及根。
	// 顺序错了不会报错，只会算出另一个根 —— 静默失败，必须显式钉住。
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)
	proof, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(proof) != 2 {
		t.Fatalf("4 叶树的证明应有 2 步，实际 %d", len(proof))
	}
	if proof[0].Hash != "b" {
		t.Fatalf("第 0 步必须是叶层兄弟 b，实际 %q（证明顺序被倒置）", proof[0].Hash)
	}
	if proof[1].Hash != HashNode("c", "d") {
		t.Fatalf("第 1 步必须是根的另一子树 H(c,d)，实际 %q", proof[1].Hash)
	}
	for i, step := range proof {
		if step.Level != i {
			t.Fatalf("第 %d 步的 Level 应为 %d，实际 %d", i, i, step.Level)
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
	ok, err := VerifyInclusion("tampered", tree.Root, proof, 0, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("tampered leaf must not verify")
	}
}

// TestInclusionProofTreeSizeMismatchMustFail 声明的 treeSize 一旦改变了
// (leafIndex, treeSize) 推导出的证明形状（长度或方向），验证必须失败。
//
// 旧实现的断言是"声明任意 treeSize 也能通过，因为树的形状由真实叶子决定" ——
// 那正是被修复的缺陷：treeSize 不参与验证，攻击者即可任意声明规模，让
// "这条记录在 N 条记录的链上"这一陈述失去意义（Merkle 根是要公示出去供外部
// 审计的）。
func TestInclusionProofTreeSizeMismatchMustFail(t *testing.T) {
	leaves := []string{"l0", "l1", "l2", "l3", "l4", "l5", "l6", "l7"}
	tree := Build(leaves)
	proof, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(proof) != 3 {
		t.Fatalf("测试前置失败：8 叶树叶 0 的证明应有 3 步，实际 %d", len(proof))
	}
	realPath := make([]byte, len(proof))
	for i, step := range proof {
		realPath[i] = step.Pos
	}

	// 不写死"哪些规模必须失败"——那会随 RFC 6962 的形状重合而漂移（ts=7 与
	// ts=8 对叶 0 的方向序列就完全相同）。真正的不变式是：
	//   (leafIndex, treeSize) 推导出的形状 ≠ 证明的形状  ⇒  必须失败。
	checkedMismatch := 0
	for ts := 1; ts <= 64; ts++ {
		want, err := expectedPath(ts, 0)
		if err != nil {
			t.Fatalf("expectedPath(%d, 0): %v", ts, err)
		}
		if samePath(want, realPath) {
			continue // 形状重合：按 RFC 6962 设计本就应通过，见下一个用例
		}
		checkedMismatch++
		if ok, _ := VerifyInclusion(tree.Leaves[0], tree.Root, proof, 0, ts); ok {
			t.Errorf("P0：treeSize=%d 推导出的形状与真实规模 8 不同，验证仍通过 —— treeSize 未参与验证", ts)
		}
	}
	if checkedMismatch < 5 {
		t.Fatalf("测试自证失败：只有 %d 个规模被判为形状不同，用例覆盖不足（可能 realPath 有误）", checkedMismatch)
	}

	// 极端规模同样必须失败
	for _, ts := range []int{1000, 1_000_000} {
		if ok, _ := VerifyInclusion(tree.Leaves[0], tree.Root, proof, 0, ts); ok {
			t.Errorf("P0：treeSize=%d 仍通过 —— treeSize 未参与验证", ts)
		}
	}
	// 正确的 treeSize 必须仍然通过（防止矫枉过正）
	if ok, err := VerifyInclusion(tree.Leaves[0], tree.Root, proof, 0, 8); err != nil || !ok {
		t.Errorf("反例失效：正确的 treeSize=8 反而被拒绝（ok=%v err=%v）", ok, err)
	}
}

func samePath(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestInclusionProofTreeSizeShapeCoincidenceIsByDesign 记录一处**不是缺陷**的
// 形状重合，避免后来者把它当成 bug 反复排查，也避免有人"修复"它而偏离 RFC 6962。
//
// RFC 6962 中 (treeSize=3, leafIndex=0) 与 (treeSize=4, leafIndex=0) 推导出的
// 方向序列都是 [右, 右]：两者的根都在 2 处切分，叶 0 一路向左。因此同一条证明
// 在两种规模下都能验证通过。这不是漏洞 —— 伪造者仍然必须复现**公示的根**，
// 而根与规模的绑定由带签名的 checkpoint 负责，本包不承担该职责。
func TestInclusionProofTreeSizeShapeCoincidenceIsByDesign(t *testing.T) {
	p3, err := expectedPath(3, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p4, err := expectedPath(4, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p3) != len(p4) {
		t.Fatalf("前提已变：两种规模的方向长度不再相同（%d vs %d），请重新评估本用例", len(p3), len(p4))
	}
	for i := range p3 {
		if p3[i] != p4[i] {
			t.Fatalf("前提已变：方向序列不再重合，本用例应改为断言'必须失败'")
		}
	}
	// 反方向：只要形状不同，就必须失败（这个不变式由上面的用例守住）。
	p5, err := expectedPath(5, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p5) != len(p3)+1 {
		t.Fatalf("前提已变：treeSize=5 的形状长度应为 3，实际 %d", len(p5))
	}
}

// TestInclusionProofIndexMismatchMustFail 用别人的叶哈希配自己的索引必须失败。
func TestInclusionProofIndexMismatchMustFail(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)
	proof1, err := tree.InclusionProof(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 叶 0 的哈希 + 叶 1 的证明 + 叶 1 的索引
	if ok, _ := VerifyInclusion("a", tree.Root, proof1, 1, 4); ok {
		t.Error("P0：叶 0 的哈希配上叶 1 的证明仍通过 —— 叶与索引未绑定")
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

// TestHashLeafIsInjective 长度前缀使序列化单射：("ab","c") 与 ("a","bc") 不得
// 碰撞，否则两条不同的批次记录在树里无法区分。
func TestHashLeafIsInjective(t *testing.T) {
	cases := [][2][2]string{
		{{"ab", "c"}, {"a", "bc"}},
		{{"seal-1", "23"}, {"seal-", "123"}},
		{{"SEAL", "CERT"}, {"SEALC", "ERT"}},
	}
	for _, c := range cases {
		if HashLeaf(c[0][0], c[0][1]) == HashLeaf(c[1][0], c[1][1]) {
			t.Errorf("叶哈希拼接歧义：HashLeaf(%q,%q) == HashLeaf(%q,%q)",
				c[0][0], c[0][1], c[1][0], c[1][1])
		}
	}
}

func TestHashNodeIsInjective(t *testing.T) {
	if HashNode("ab", "c") == HashNode("a", "bc") {
		t.Fatal("HashNode 存在拼接歧义 —— 长度前缀未生效")
	}
}

func TestVerifyInclusionSingleLeaf(t *testing.T) {
	tree := Build([]string{"leaf1"})
	ok, err := VerifyInclusion("leaf1", tree.Root, nil, 0, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("single leaf must verify with empty proof")
	}
	ok, err = VerifyInclusion("tampered", tree.Root, nil, 0, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("tampered single leaf must not verify")
	}
}

// TestVerifyInclusionRejectsOutOfRangeIndex leafIndex 越界必须返回 error，
// 而不是静默返回 false（"查不到"与"参数非法"必须可区分）。
func TestVerifyInclusionRejectsOutOfRangeIndex(t *testing.T) {
	tree := Build([]string{"a", "b", "c", "d"})
	for _, idx := range []int{-1, 4, 100} {
		ok, err := VerifyInclusion("a", tree.Root, nil, idx, 4)
		if err == nil {
			t.Errorf("leafIndex=%d 越界应返回 error，实际 ok=%v", idx, ok)
		}
	}
	if _, err := VerifyInclusion("a", tree.Root, nil, 0, 0); err == nil {
		t.Error("treeSize=0 应返回 error")
	}
}

// TestVerifyInclusionRejectsWrongLevel 证明步骤自报的 Level 与它在切片中的位置
// 不符时必须被拒绝。顺序由切片位置决定，Level 是与之一致的元数据；不一致说明
// 证明被手工拼装过，应当拒绝而不是继续计算。
func TestVerifyInclusionRejectsWrongLevel(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	tree := Build(leaves)
	proof, err := tree.InclusionProof(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(proof) == 0 {
		t.Fatal("测试前置失败：4 叶树的证明不应为空")
	}
	tampered := make([]ProofStep, len(proof))
	copy(tampered, proof)
	tampered[0].Level = 9

	ok, err := VerifyInclusion(tree.Leaves[1], tree.Root, tampered, 1, 4)
	if err == nil {
		t.Error("P0：Level 被篡改为 9 仍不报错 —— Level 与切片位置的一致性未被校验")
	}
	if ok {
		t.Error("P0：Level 被篡改后仍返回 true")
	}
}

func TestInclusionProofOutOfRangeIndexReturnsError(t *testing.T) {
	tree := Build([]string{"a", "b"})
	for _, idx := range []int{-1, 2, 10} {
		if _, err := tree.InclusionProof(idx); err == nil {
			t.Errorf("InclusionProof(%d) 越界应返回 error", idx)
		}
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
	// 层按"距根的距离"编号，故 counts = [1, 2, 4]。
	if counts[0] != 1 || counts[1] != 2 || counts[2] != 4 {
		t.Fatalf("expected counts [1,2,4], got %v", counts)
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
		ok, err := VerifyInclusion(leaves[i], tree.Root, proof, i, 8)
		if err != nil {
			t.Fatalf("leaf %d: unexpected error: %v", i, err)
		}
		if !ok {
			t.Fatalf("leaf %d proof must verify", i)
		}
	}
}

// TestBuildLeafHashesRoundTrip 服务层入口：seal + cert_no → 叶哈希 → 树 → 证明。
func TestBuildLeafHashesRoundTrip(t *testing.T) {
	seals := []string{"seal-a", "seal-b", "seal-c"}
	nos := []string{"CERT-1", "CERT-2", "CERT-3"}
	hashes, err := BuildLeafHashes(seals, nos)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(hashes) != 3 {
		t.Fatalf("expected 3 leaf hashes, got %d", len(hashes))
	}
	if hashes[0] != HashLeaf("seal-a", "CERT-1") {
		t.Fatalf("leaf 0 与 HashLeaf 定义不一致：%q", hashes[0])
	}
	tree := Build(hashes)
	proof, err := tree.InclusionProof(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ok, err := VerifyInclusion(hashes[1], tree.Root, proof, 1, 3)
	if err != nil || !ok {
		t.Fatalf("往返失败：ok=%v err=%v", ok, err)
	}
}

// TestBuildLeafHashesMismatchReturnsError 数据不一致必须返回 error 而非 panic。
func TestBuildLeafHashesMismatchReturnsError(t *testing.T) {
	hashes, err := BuildLeafHashes([]string{"a", "b"}, []string{"1"})
	if err == nil {
		t.Fatalf("入参长度不等时应返回 error，实际 hashes=%v", hashes)
	}
	if hashes != nil {
		t.Fatal("出错时不得同时返回非空切片（调用方可能忽略 err 继续使用）")
	}
}

// TestSplitPointMatchesRFC6962 splitPoint(n) 必须是"小于 n 的最大 2 次幂"。
func TestSplitPointMatchesRFC6962(t *testing.T) {
	cases := map[int]int{2: 1, 3: 2, 4: 2, 5: 4, 6: 4, 7: 4, 8: 4, 9: 8, 16: 8, 17: 16}
	for n, want := range cases {
		if got := splitPoint(n); got != want {
			t.Errorf("splitPoint(%d) = %d, want %d", n, got, want)
		}
	}
	if got := splitPoint(1); got != 0 {
		t.Errorf("splitPoint(1) = %d, want 0（单叶子树不再切分）", got)
	}
}

// TestProofLengthGrowsLogarithmically 证明长度必须是 O(log n)，这是 Merkle 树
// 相对哈希链的全部价值所在 —— 若退化为 O(n) 则应直接用哈希链。
func TestProofLengthGrowsLogarithmically(t *testing.T) {
	for _, n := range []int{1, 2, 8, 64, 256, 1024} {
		leaves := make([]string, n)
		for i := range leaves {
			leaves[i] = fmt.Sprintf("leaf-%06d", i)
		}
		tree := Build(leaves)
		proof, err := tree.InclusionProof(n / 2)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if len(proof) > 2*ceilLog2(n)+1 {
			t.Errorf("n=%d 的证明长度 %d 超出对数上界", n, len(proof))
		}
	}
}

// ceilLog2 returns ceil(log2(n)) for n >= 1.
func ceilLog2(n int) int {
	k, v := 0, 1
	for v < n {
		v *= 2
		k++
	}
	return k
}
