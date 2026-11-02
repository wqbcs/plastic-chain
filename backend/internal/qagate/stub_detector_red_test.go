// Package qagate 是质量门禁（quality gate）专用测试包。
//
// 它**不是业务代码**，只承载「对源码事实做只读断言」的红灯用例，用于把
// 团长实测发现的缺陷固化成 CI 里会失败的闸门。所有用例只读文件、不改实现。
//
// 存放独立目录的原因：这些用例断言的是**跨包源码事实**（handler / app / middleware /
// pkg），放业务包内会造成循环依赖与包内噪声；独立包可一条命令全量执行：
//
//	cd backend && go test -count=1 ./internal/qagate/
package qagate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// repoRoot 向上逐级寻找仓库根。
//
// 判据是「该目录下存在 backend/go.mod」——**不能**只找 go.mod：本包就在
// backend/ 下，只找 go.mod 会在第一级就误命中 backend/ 本身，于是
// readRepoFile("backend/internal/...") 拼出 backend/backend/internal/...，
// 后续所有用例都以「读取失败」告终。
//
// 这一后果比门禁失败更糟：一条**因为错误原因失败**的红灯，会让人以为它在
// 正常工作（"反正是红的"），从而掩盖它本该守住的事实。定位失败必须显式
// Fatalf，绝不静默退回 cwd。
func repoRoot(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	dir := cwd
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "backend", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("无法定位仓库根（cwd=%s）：向上 8 级内未找到 backend/go.mod。"+
		"若目录结构已变更，请同步修正 repoRoot —— 定位不到必须报错，"+
		"否则所有跨包断言都会以「文件不存在」这种错误原因失败。", cwd)
	return ""
}

// readRepoFile 按仓库相对路径读取文件。
func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", rel, err)
	}
	return string(b)
}

// parseGoFile 解析仓库内的 Go 源文件。
func parseGoFile(t *testing.T, rel string) (*ast.File, *token.FileSet) {
	t.Helper()
	fset := token.NewFileSet()
	src := readRepoFile(t, rel)
	f, err := parser.ParseFile(fset, filepath.Join(repoRoot(t), rel), src, parser.ParseComments)
	if err != nil {
		t.Fatalf("解析 %s 失败：%v", rel, err)
	}
	return f, fset
}

// ---------------------------------------------------------------------------
// 缺陷 3：空返回桩（C-2）
// ---------------------------------------------------------------------------
//
// # 检测口径（2026-10-02 重写）
//
// 旧口径是「函数体内出现任何空复合字面量」，两个方向都错：
//
//   - **误报**：`var updates map[string]interface{}`、真实 handler 里的空字面量
//     都会被计入；更严重的是 `ArchivePlan` 这类**真的调用了服务**再返回
//     `{"status":"ok"}` 的 handler 会被当成桩。
//   - **漏报**：`gin.H{"status": "ok"}`、`gin.H{"id": 1}`、
//     `gin.H{"token": "test-token"}`、`gin.H{"progress": 0.5}` 一个空字面量都没有，
//     却同样是对外撒谎 —— 前端拿到 200 和一个编造的值，与拿到空列表没有区别，
//     甚至更糟（空列表还能看出"没数据"，编造值看不出来）。
//
// 真正的判据是「这个端点到底有没有做事」：
//
//	返回 2xx 且响应体**全部由常量构成**，且函数体**从未调用过任何服务方法**。
//
// 两条同时成立才判为桩。只满足第一条的是"成功但无数据可返回"的合法响应。

// hardcodedResp 是一处「写死的 2xx 响应」。
type hardcodedResp struct {
	Line    int
	Payload string
}

// isConstantExpr 判断表达式是否完全由字面量/空复合字面量构成（无任何真实数据来源）。
func isConstantExpr(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		// nil / true / false 是常量；其它标识符（变量、参数、字段）一律视为真实来源。
		return x.Name == "nil" || x.Name == "true" || x.Name == "false"
	case *ast.CompositeLit:
		if len(x.Elts) == 0 {
			return true // 空列表 / 空 map：最典型的不诚实返回
		}
		for _, el := range x.Elts {
			if !isConstantExpr(el) {
				return false
			}
		}
		return true
	case *ast.KeyValueExpr:
		return isConstantExpr(x.Key) && isConstantExpr(x.Value)
	case *ast.UnaryExpr:
		return isConstantExpr(x.X)
	case *ast.ParenExpr:
		return isConstantExpr(x.X)
	default:
		return false
	}
}

// isSuccessStatus 判断状态码字面量是否为 2xx 成功。
func isSuccessStatus(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if ident, ok := sel.X.(*ast.Ident); !ok || ident.Name != "http" {
		return false
	}
	switch sel.Sel.Name {
	case "StatusOK", "StatusCreated", "StatusAccepted", "StatusNoContent":
		return true
	}
	return false
}

// renderPayload 把响应体表达式按源码文本还原，供失败信息里定位。
func renderPayload(fset *token.FileSet, e ast.Expr) string {
	var buf strings.Builder
	if err := printer.Fprint(&buf, fset, e); err != nil {
		return "(渲染失败)"
	}
	s := buf.String()
	if len(s) > 90 {
		s = s[:90] + "…"
	}
	return strings.ReplaceAll(s, "\n", " ")
}

// callsServiceMethod 判断函数体是否调用过 `<recv>.<field>.<method>(...)`。
// 这是"这个端点真的去查了服务/数据库"的证据。
func callsServiceMethod(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		inner, ok := sel.X.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if _, ok := inner.X.(*ast.Ident); ok {
			found = true
		}
		return true
	})
	return found
}

// stubFile 是「声明式未开放端点」的存放文件（原 stub_handlers.go 按域拆分后，
// 501 桩统一迁往 pending_handlers.go；扫描口径随之迁移，语义不变）。
const stubFile = "backend/internal/handler/pending_handlers.go"

// scanStubHandlers 扫描 stubFile，返回每个桩函数及其写死响应。
func scanStubHandlers(t *testing.T) map[string][]hardcodedResp {
	t.Helper()
	f, fset := parseGoFile(t, stubFile)
	out := map[string][]hardcodedResp{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			if len(fn.Recv.List[0].Names) > 0 {
				name = fn.Recv.List[0].Names[0].Name + "." + name
			}
		}
		if callsServiceMethod(fn) {
			continue // 真的调用了服务 —— 不是桩
		}
		var hits []hardcodedResp
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "JSON" || len(call.Args) != 2 {
				return true
			}
			if !isSuccessStatus(call.Args[0]) {
				return true
			}
			lit, ok := call.Args[1].(*ast.CompositeLit)
			if !ok || !isConstantExpr(lit) {
				return true
			}
			hits = append(hits, hardcodedResp{
				Line:    fset.Position(call.Pos()).Line,
				Payload: renderPayload(fset, call.Args[1]),
			})
			return true
		})
		if len(hits) > 0 {
			out[name] = hits
		}
	}
	return out
}

// TestStubHandlersMustNotReturnEmptyData_RED 反向断言：
// stub_handlers.go 不得存在任何「写死的 2xx 响应」—— 它们在生产上表现为
// HTTP 200 + 空列表或编造值，前端看到的是空壳页面或假数据，而路由层完全无法
// 区分真/假实现（C-2）。
func TestStubHandlersMustNotReturnEmptyData_RED(t *testing.T) {
	stubs := scanStubHandlers(t)
	if len(stubs) == 0 {
		t.Logf("未发现写死响应桩")
		return
	}

	names := make([]string, 0, len(stubs))
	total := 0
	for k, v := range stubs {
		names = append(names, k)
		total += len(v)
	}
	sort.Strings(names)

	// 全量输出：门禁失败时清单就是施工单，截断会让"还剩几个"永远查不清。
	lines := make([]string, 0, len(names))
	for _, n := range names {
		for _, h := range stubs[n] {
			lines = append(lines, fmt.Sprintf("%s:%d  %s", n, h.Line, h.Payload))
		}
	}

	t.Errorf("P0（C-2）：stub_handlers.go 仍有 %d 个函数直接返回写死的 2xx 数据，合计 %d 处。"+
		"口径：响应体全部由常量构成 **且** 函数体从未调用任何服务方法（每次运行现算，不写死快照数字）。\n"+
		"受影响位置：\n  %s\n"+
		"处置：逐条判定「实现 or 返回 501 Not Implemented」；"+
		"**禁止**为这些桩写契约测试刷覆盖率（裁定③）。",
		len(stubs), total, strings.Join(lines, "\n  "))
}

// TestStubHandlersMustBeAuditableFromRouter_RED 可审计性断言：
// app.go 中 grep "stub" 命中 0 —— 空桩以正常 handler 形态挂载，路由层无法区分。
// 要求：要么路由清单能标记桩，要么桩文件已被清空；二者都不成立即阻断。
func TestStubHandlersMustBeAuditableFromRouter_RED(t *testing.T) {
	appSrc := readRepoFile(t, "backend/internal/app/app.go")
	stubMarked := strings.Contains(strings.ToLower(appSrc), "stub")
	stubs := scanStubHandlers(t)

	if len(stubs) > 0 && !stubMarked {
		t.Errorf("P0（C-2 加重情节）：app.go 中 grep stub 命中 0，而 stub_handlers.go 仍有 %d 个空返回函数"+
			"以**正常 handler 形态**挂载 —— 路由层完全无法区分真/假实现，"+
			"「不可审计」从文档层下沉到代码层。修复方向：删除桩，或在路由注册处统一标记并纳入 D-03 端点登记表。",
			len(stubs))
	}
}

// TestStubConstructorsRegisteredInApp_RED 枚举：哪些空返回构造器真的被 app.go 注册了。
// 这是一条**盘点用例**，输出清单供实施阶段逐条判定；只要存在 ≥1 个即判红。
func TestStubConstructorsRegisteredInApp_RED(t *testing.T) {
	stubs := scanStubHandlers(t)
	if len(stubs) == 0 {
		return
	}
	appSrc := readRepoFile(t, "backend/internal/app/app.go")

	// 抽取 stubFile 中所有 NewXxx 构造器名
	f, _ := parseGoFile(t, stubFile)
	var ctors []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if strings.HasPrefix(fn.Name.Name, "New") {
			ctors = append(ctors, fn.Name.Name)
		}
	}
	sort.Strings(ctors)

	var registered []string
	for _, c := range ctors {
		if strings.Contains(appSrc, c+"(") {
			registered = append(registered, c)
		}
	}
	if len(registered) == 0 {
		return
	}
	sample := registered
	if len(sample) > 20 {
		sample = append(sample[:20], fmt.Sprintf("…共 %d 个", len(registered)))
	}
	t.Errorf("P0（C-2）：以下空返回桩构造器在 app.go 中被正常实例化并注册路由（共 %d 个）：\n  %s\n"+
		"这些端点对外返回 200 + 空数据，前端呈现为空壳页面，且无法用 grep/路由清单做存量盘点。",
		len(registered), strings.Join(sample, "\n  "))
}
