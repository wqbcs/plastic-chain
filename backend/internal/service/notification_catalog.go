package service

// NotificationEventOption 是 C 端「通知订阅」页面可展示的一类事件。
//
// 这里的每一项都必须有代码里真实发生的 Notify 调用，否则用户会订阅到一类
// 永远不会到达的通知——这是对外承诺与实现不一致，比「暂未开放」更糟。
// 管理端广播可以使用任意 event_type，不属于本目录（无法枚举）。
type NotificationEventOption struct {
	EventType string `json:"event_type"`
	Label     string `json:"label"`
}

// notificationEventCatalog 是系统自动向用户发出的通知事件全集。
//
// 新增事件时先补这里、再补调用点；反之亦然。对应的守卫测试见
// notification_catalog_test.go（扫描调用点，防止目录与实现漂移）。
var notificationEventCatalog = []NotificationEventOption{
	{EventType: "verify_pass", Label: "核验通过"},
	{EventType: "streak_unlock", Label: "连续投放徽章"},
	{EventType: "planet_unlock", Label: "星球解锁"},
	// 回收单过期是真实高频事件（历史库里 20 条），此前调用点写的是
	// "RECYCLING_ORDER_EXPIRED"（全大写）——既没进本目录，也让订阅页少了一类、
	// C 端只能把它显示成笼统的「通知」。事件码统一小写下划线，与其它三类一致。
	{EventType: "recycling_order_expired", Label: "回收单过期"},
	// FE-10 申诉裁决回告：后台受理用户申诉后通知本人结论。
	{EventType: "appeal_resolved", Label: "申诉裁决结果"},
}

// NotificationEventCatalog 返回目录副本，避免调用方修改共享切片。
func NotificationEventCatalog() []NotificationEventOption {
	out := make([]NotificationEventOption, len(notificationEventCatalog))
	copy(out, notificationEventCatalog)
	return out
}

// IsKnownNotificationEventType 判断事件类型是否属于系统真实发出的事件。
// 写订阅偏好时用它做白名单校验，避免把拼写错误或任意字符串落库。
func IsKnownNotificationEventType(eventType string) bool {
	for _, opt := range notificationEventCatalog {
		if opt.EventType == eventType {
			return true
		}
	}
	return false
}
