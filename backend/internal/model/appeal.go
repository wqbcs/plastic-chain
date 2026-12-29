package model

import "time"

// Appeal 是用户对「被驳回 / 积分未到账」回收单发起的申诉工单（FE-10）。
//
// 为什么需要它：R14 §152 实测——行业口碑崩塌的直接诱因是「拒收无解释 + 客服失联」。
// 仓内已有 RejectOrder 与满意度调研，但此前没有任何用户侧申诉通道；用户被驳回后
// 只能离开产品去外部投诉。Appeal 把这条内部闭环补上：用户提交理由与证据 → 后台
// 受理裁决 → 结论回写，全程可追溯。
//
// 状态机与 ProductionBatch 同款：纯函数 AppealCanTransition 裁决合法迁移，service 层
// 调用后落库，不把状态分支散落在 handler 里。
type Appeal struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderID     uint64 `gorm:"column:order_id;type:bigint unsigned;not null;index" json:"order_id"`
	UserID      uint64 `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	ReasonCode  string `gorm:"column:reason_code;type:varchar(24);not null;default:'OTHER';index" json:"reason_code"`
	Description string `gorm:"column:description;type:varchar(512);default:''" json:"description"`
	// ImageURLs 证据图链接，JSON 数组文本（对齐 recycling_orders.image_url 单列 + 文本的做法，
	// 规避 MySQL/sqlite JSON 类型差异）。
	ImageURLs  string     `gorm:"column:image_urls;type:varchar(512);default:''" json:"image_urls"`
	Status     string     `gorm:"column:status;type:varchar(16);not null;default:'OPEN';index" json:"status"`
	HandlerID  uint64     `gorm:"column:handler_id;type:bigint unsigned" json:"handler_id"`
	Resolution string     `gorm:"column:resolution;type:varchar(512);default:''" json:"resolution"`
	DueAt      *time.Time `gorm:"column:due_at" json:"due_at"`
	ResolvedAt *time.Time `gorm:"column:resolved_at" json:"resolved_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (Appeal) TableName() string { return "appeals" }

// 申诉状态常量。OPEN 待受理；RESOLVED 已裁决（维持或改判）；CLOSED 已关闭（用户撤回 /
// 运营终止）。RESOLVED / CLOSED 均为终态。
const (
	AppealOpen     = "OPEN"
	AppealResolved = "RESOLVED"
	AppealClosed   = "CLOSED"
)

// 申诉理由码，与 M 端 VerifyScan 的四个拒绝原因一一对应（结构化落库，便于后台按码聚合）。
const (
	AppealReasonMaterialMismatch = "MATERIAL_MISMATCH"
	AppealReasonWeightDiff       = "WEIGHT_DIFF"
	AppealReasonNotOffsite       = "NOT_OFFSITE"
	AppealReasonOther            = "OTHER"
)

// AppealReasons 是全部合法理由码，供入参校验与前端下拉对齐。
var AppealReasons = []string{
	AppealReasonMaterialMismatch,
	AppealReasonWeightDiff,
	AppealReasonNotOffsite,
	AppealReasonOther,
}

// AppealCanTransition reports whether a from→to status move is allowed.
// 仅允许 OPEN → RESOLVED / CLOSED；两个终态不可再迁出，同状态不视为迁移。
func AppealCanTransition(from, to string) bool {
	if from == to {
		return false
	}
	if from != AppealOpen {
		return false
	}
	return to == AppealResolved || to == AppealClosed
}

// IsAppealReason 校验理由码是否在合法集合内。
func IsAppealReason(code string) bool {
	for _, v := range AppealReasons {
		if v == code {
			return true
		}
	}
	return false
}
