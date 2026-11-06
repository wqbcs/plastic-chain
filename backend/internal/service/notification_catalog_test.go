package service

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// notifyCallEventTypeRe 抓取真实调用点里的第一个字符串字面量（事件类型），
// 允许跨行（recycling_service.go 的调用是多行的）。
var notifyCallEventTypeRe = regexp.MustCompile(`Notify\(\s*[^,\n]*,\s*(?:\n\s*)?"([a-z_]+)"`)

// sourceFileRe 匹配参与扫描的非测试 Go 源文件。
var sourceFileRe = regexp.MustCompile(`^[^_].*\.go$`)

// TestNotificationEventCatalog_MatchesEmittedEvents 是防漂移守卫：
// 「通知订阅」目录里的每个事件都必须真的有 Notify 调用，反之亦然。
// 少了 → 用户订阅后永远收不到；多了 → 用户看不到自己其实会收到的通知。
func TestNotificationEventCatalog_MatchesEmittedEvents(t *testing.T) {
	emitted, err := scanEmittedNotifyEventTypes(".")
	if err != nil {
		t.Fatalf("扫描 Notify 调用点失败: %v", err)
	}

	listed := make(map[string]bool, len(notificationEventCatalog))
	for _, opt := range notificationEventCatalog {
		listed[opt.EventType] = true
	}

	for _, et := range emitted {
		if !listed[et] {
			t.Errorf("事件 %q 有真实 Notify 调用，但未登记在通知订阅目录：用户无法关闭它", et)
		}
	}
	for et := range listed {
		found := false
		for _, e := range emitted {
			if e == et {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("目录登记了 %q，但没有任何 Notify 调用：用户订阅的是一类永远不会到达的通知", et)
		}
	}
}

// scanEmittedNotifyEventTypes 扫描目录下非测试 Go 文件的 Notify 调用点。
func scanEmittedNotifyEventTypes(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), "_test.go") || !sourceFileRe.MatchString(entry.Name()) {
			continue
		}
		b, err := os.ReadFile(entry.Name())
		if err != nil {
			return nil, err
		}
		for _, m := range notifyCallEventTypeRe.FindAllStringSubmatch(string(b), -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out, nil
}
