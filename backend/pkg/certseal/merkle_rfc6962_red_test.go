package certseal

// 本文件是「先红后绿」证据链的第二阶段。
//
// 背景（团长实测 + 架构师复核）：backend/pkg/certseal/merkle.go 在包注释中宣称
// 对齐 RFC 6962，但旧实现存在五处缺陷（详见 merkle.go 的 "RFC 6962 conformance"
// 一节）：域分离缺失（投影攻击）、拼接歧义、treeSize 语义落空、方向由证明者
// 自报、BuildLeafHashes panic。
//
// 2026-10-02 已重写为真正的 RFC 6962（在小于 n 的最大 2 次幂处切分，
// 而非"复制末叶"）。原 *_RED 反向断言转为正向断言（保留编号以维持证据链
// 可追溯），*_EXPOSES_VULN 漏洞存在性证明已删除 —— 它们修复后转红，
// 使命完成。
//
// 命名约定（随修复更新）：
//   TestR<sub>_<性质> = 正向断言：实现必须满足该性质，违反即判负。

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// 一、域分离 + 结构校验：内节点不得冒充叶节点（投影攻击）
// ---------------------------------------------------------------------------

// TestR01_InternalNodeMustNotBeAcceptedAsLeaf 把第 1 层的**内节点摘要**当作
// 叶哈希提交，并配一条伪造证明，必须被拒绝。
//
// 双重防线：
//  1. 密码学防线 —— 内节点用 0x01 前缀、叶用 0x00 前缀，二者不同形；
//  2. 结构防线 —— 4 叶树的合法证明长度恒为 2，伪造证明只有 1 步，
//     在 (leafIndex, treeSize) 推导出的应有长度面前必然不匹配。
// 只靠 1 不够：若验证方接受调用方传入的 leafHash 而不自行重算叶哈希，
// 单有域分离前缀也拦不住。所以两条都要有。
func TestR01_InternalNodeMustNotBeAcceptedAsLeaf(t *testing.T) {
	leaves := []string{"aa", "bb", "cc", "dd"}
	tree := Build(leaves)
	if tree.Depth() != 3 {
		t.Fatalf("预期 4 叶产生 3 层，实际 %d 层", tree.Depth())
	}
	n0 := tree.LevelHashes[1][0]
	n1 := tree.LevelHashes[1][1]
	if n0 == tree.Root || n1 == tree.Root {
		t.Fatalf("测试前置失败：内节点不应等于 root")
	}

	forgedProof := []ProofStep{{Hash: n1, Pos: 1, Level: 0}}

	// 对每一个合法 leafIndex 尝试：都必须失败
	accepted := false
	for idx := 0; idx < len(leaves); idx++ {
		ok, err := VerifyInclusion(n0, tree.Root, forgedProof, idx, len(leaves))
		if err == nil && ok {
			accepted = true
			t.Errorf("P0：leafIndex=%d 时内节点摘要 %s… 被当作叶哈希接受 —— 投影攻击成立",
				idx, n0[:16])
		}
	}
	if accepted {
		t.Fatal("P0 密码学缺陷：投影攻击未被阻断")
	}
}

// TestR01b_LeafHashDomainIsSeparatedFromNodeHash 叶哈希与节点哈希必须不可能相等。
func TestR01b_LeafHashDomainIsSeparatedFromNodeHash(t *testing.T) {
	leaf := HashLeaf("anything", "anycert")
	node := HashNode("anything", "anycert")
	if leaf == node {
		t.Fatalf("P0：HashLeaf 与 HashNode 输出相同 —— 域分离前缀失效（leaf=%s node=%s）", leaf, node)
	}
	// 逐用例确认：任意内容下都不应碰撞
	for _, s := range []string{"", "a", "ab", "seal-1"} {
		for _, c := range []string{"", "1", "23"} {
			if HashLeaf(s, c) == HashNode(s, c) {
				t.Fatalf("P0：HashLeaf(%q,%q) == HashNode(%q,%q)", s, s, c, c)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// 二、拼接歧义：不同 (seal, cert_no) 不得产生相同叶哈希
// ---------------------------------------------------------------------------

func TestR02_HashLeafMustNotBeConcatenationAmbiguous(t *testing.T) {
	cases := [][2][2]string{
		{{"ab", "c"}, {"a", "bc"}},
		{{"seal-1", "23"}, {"seal-", "123"}},
		{{"SEAL", "CERT"}, {"SEALC", "ERT"}},
	}
	for _, c := range cases {
		a, b := c[0], c[1]
		if HashLeaf(a[0], a[1]) == HashLeaf(b[0], b[1]) {
			t.Errorf("P0：叶哈希拼接歧义 —— HashLeaf(%q,%q) == HashLeaf(%q,%q) == %s。"+
				"长度前缀未生效，两条不同批次记录在树里无法区分。",
				a[0], a[1], b[0], b[1], HashLeaf(a[0], a[1])[:16])
		}
	}
}

// TestR02b_HashNodeMustNotBeConcatenationAmbiguous 内节点同样需要长度前缀。
func TestR02b_HashNodeMustNotBeConcatenationAmbiguous(t *testing.T) {
	if HashNode("ab", "c") == HashNode("a", "bc") {
		t.Fatal("P0：HashNode 存在拼接歧义 —— 长度前缀未生效")
	}
}

// ---------------------------------------------------------------------------
// 三、treeSize / leafIndex 必须真正参与验证
// ---------------------------------------------------------------------------

func TestR03_VerifyInclusionMustEnforceTreeSize(t *testing.T) {
	leaves := []string{"l0", "l1", "l2", "l3", "l4", "l5", "l6", "l7"}
	tree := Build(leaves)
	proof, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("InclusionProof: %v", err)
	}
	for _, ts := range []int{2, 3, 1000, 1_000_000} {
		ok, _ := VerifyInclusion(tree.Leaves[0], tree.Root, proof, 0, ts)
		if ok {
			t.Errorf("P0：treeSize=%d 与真实树规模 %d 不符，验证仍返回 true。"+
				"treeSize 必须参与证明长度/方向的推导，不能只做 >0 检查。",
				ts, len(leaves))
		}
	}
	// 正确 treeSize 必须仍然通过（防止矫枉过正）
	if ok, err := VerifyInclusion(tree.Leaves[0], tree.Root, proof, 0, len(leaves)); err != nil || !ok {
		t.Errorf("反例失效：正确的 treeSize=%d 反而被拒绝（ok=%v err=%v）", len(leaves), ok, err)
	}
}

func TestR04_VerifyInclusionMustRejectLeafIndexBeyondTreeSize(t *testing.T) {
	tree := Build([]string{"l0", "l1", "l2", "l3"})
	proof, err := tree.InclusionProof(0)
	if err != nil {
		t.Fatalf("InclusionProof: %v", err)
	}
	for _, idx := range []int{-1, 4, 5, 1000} {
		ok, err := VerifyInclusion(tree.Leaves[0], tree.Root, proof, idx, 4)
		if err == nil && ok {
			t.Errorf("P0：leafIndex=%d 越界（treeSize=4）仍通过 —— RFC 6962 要求 leafIndex < treeSize", idx)
		}
	}
}

// TestR05_ProofDirectionMustNotBeTrusted 方向必须由 (leafIndex, treeSize) 推导，
// 证明者自报的 Pos 只能作为交叉校验项 —— 不一致即失败。
func TestR05_ProofDirectionMustNotBeTrusted(t *testing.T) {
	// 6 叶树：splitPoint(6)=4，leaf 0..3 在左（size 4），leaf 4..5 在右（size 2）
	tree := Build([]string{"a", "b", "c", "d", "e", "f"})
	proof, err := tree.InclusionProof(5)
	if err != nil {
		t.Fatalf("InclusionProof: %v", err)
	}
	if len(proof) == 0 {
		t.Fatal("6 叶树的叶 5 证明不应为空")
	}

	// 翻转第一步的 Pos：推导值不允许跟随自报值
	tampered := make([]ProofStep, len(proof))
	copy(tampered, proof)
	tampered[0].Pos ^= 1

	ok, err := VerifyInclusion(tree.Leaves[5], tree.Root, tampered, 5, 6)
	if err == nil && ok {
		t.Errorf("P0：被翻转的 Pos 仍通过验证 —— 方向仍在信任证明者自报值")
	}
}

// ---------------------------------------------------------------------------
// 四、往返一致性：n=1..24 全树全叶
// ---------------------------------------------------------------------------

func TestR06_InclusionProofRoundTripAllTreeSizes(t *testing.T) {
	var broken []string
	for n := 1; n <= 24; n++ {
		leaves := make([]string, 0, n)
		for i := 0; i < n; i++ {
			leaves = append(leaves, fmt.Sprintf("leaf-%02d", i))
		}
		tree := Build(leaves)
		for idx := 0; idx < n; idx++ {
			proof, err := tree.InclusionProof(idx)
			if err != nil {
				broken = append(broken, fmt.Sprintf("n=%d idx=%d: InclusionProof err=%v", n, idx, err))
				continue
			}
			ok, err := VerifyInclusion(tree.Leaves[idx], tree.Root, proof, idx, n)
			if err != nil || !ok {
				broken = append(broken, fmt.Sprintf("n=%d idx=%d: ok=%v err=%v proofLen=%d depth=%d",
					n, idx, ok, err, len(proof), tree.Depth()))
			}
		}
	}
	if len(broken) > 0 {
		t.Errorf("包含性证明往返失败 %d 例（实现无法自证其正确性）：\n  %s",
			len(broken), strings.Join(broken, "\n  "))
	}
}

// TestR06b_TreeShapeFollowsRFC6962Split 形状自证：非 2 次幂的树必须按
// "小于 n 的最大 2 次幂"切分，而不是复制最后一个叶子。
// n=3 时：左子树 2 叶、右子树 1 叶，根 = H(H(l0,l1), l2)。
func TestR06b_TreeShapeFollowsRFC6962Split(t *testing.T) {
	l0, l1, l2 := "l0", "l1", "l2"
	tree := Build([]string{l0, l1, l2})

	want := HashNode(HashNode(l0, l1), l2)
	if tree.Root != want {
		t.Fatalf("P0：n=3 的根不符合 RFC 6962 切分语义\n got=%s\nwant=%s", tree.Root, want)
	}

	// 复制末叶的旧语义会得到 H(H(l0,l1), H(l2,l2))，必须不相等
	legacy := HashNode(HashNode(l0, l1), HashNode(l2, l2))
	if tree.Root == legacy {
		t.Fatal("P0：仍在复制末叶 —— 那不是 RFC 6962，外部 CT 验证器无法复现该根")
	}
}

// ---------------------------------------------------------------------------
// 五、负空间对照（必须保持绿；G-01 变异验证的基线）
// ---------------------------------------------------------------------------

func TestR07_VerifyInclusionRejectsTamperedSibling(t *testing.T) {
	tree := Build([]string{"a", "b", "c", "d", "e", "f"})
	proof, err := tree.InclusionProof(2)
	if err != nil {
		t.Fatalf("InclusionProof: %v", err)
	}
	tampered := make([]ProofStep, len(proof))
	copy(tampered, proof)
	tampered[0].Hash = strings.Repeat("f", 64)

	if ok, _ := VerifyInclusion(tree.Leaves[2], tree.Root, tampered, 2, 6); ok {
		t.Errorf("负空间失效：篡改兄弟哈希后仍返回 true —— 该负空间用例为假绿")
	}
}

// TestR08_VerifyInclusionRejectsTamperedRoot 期望根被篡改时必须失败。
func TestR08_VerifyInclusionRejectsTamperedRoot(t *testing.T) {
	tree := Build([]string{"a", "b", "c", "d"})
	proof, err := tree.InclusionProof(1)
	if err != nil {
		t.Fatalf("InclusionProof: %v", err)
	}
	if ok, _ := VerifyInclusion(tree.Leaves[1], strings.Repeat("0", 64), proof, 1, 4); ok {
		t.Errorf("负空间失效：期望根被篡改后仍返回 true")
	}
}

// ---------------------------------------------------------------------------
// 六、库函数不得 panic + 死代码/空块静态门禁
// ---------------------------------------------------------------------------

func TestR09_BuildLeafHashesMustNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("P0：BuildLeafHashes 在入参长度不等时 panic(%v)。"+
				"库函数 panic 会在 Gin 无 recover 的路径上放大为进程级故障。", r)
		}
	}()
	hashes, err := BuildLeafHashes([]string{"a", "b"}, []string{"1"})
	if err == nil {
		t.Errorf("P0：入参长度不等时应返回 error，实际返回 nil（hashes=%v）", hashes)
	}
	if hashes != nil {
		t.Errorf("P0：出错时不得同时返回非空切片（调用方可能忽略 err 继续使用）")
	}

	// 正常路径不受影响
	ok, err := BuildLeafHashes([]string{"a", "b"}, []string{"1", "2"})
	if err != nil || len(ok) != 2 {
		t.Errorf("正常路径被破坏：hashes=%v err=%v", ok, err)
	}
}

func TestR10_MerkleSourceMustNotContainDeadCodeOrEmptyIfBlock(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("未找到包内源文件：%v", err)
	}

	fset := token.NewFileSet()
	identHits := 0
	declared := false
	var emptyIf []string

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读取 %s：%v", f, err)
		}
		file, err := parser.ParseFile(fset, f, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("解析 %s：%v", f, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Name != nil && x.Name.Name == "uint64ToBytes" {
					declared = true
				}
			case *ast.Ident:
				if x.Name == "uint64ToBytes" {
					identHits++
				}
			case *ast.IfStmt:
				if x.Body != nil && len(x.Body.List) == 0 {
					emptyIf = append(emptyIf, fmt.Sprintf("%s:%d", f, fset.Position(x.Pos()).Line))
				}
			}
			return true
		})
	}

	if declared && identHits <= 1 {
		t.Errorf("G-01a：uint64ToBytes 已声明但标识符仅出现 %d 次（仅定义处）= 死代码；"+
			"仅服务于它的 encoding/binary 导入同样应删除。", identHits)
	}
	if len(emptyIf) > 0 {
		t.Errorf("G-01a：存在 %d 处空 if 块（%v），掩盖了索引推进逻辑的真实语义，应删除。",
			len(emptyIf), emptyIf)
	}
}
