package model

import "time"

// ProjectMember is the *competition core team* roster (参赛核心成员).
//
// Why this is NOT model.Team / model.TeamMember
// ---------------------------------------------
// R11's Team/TeamMember model backs the C-end gamification leaderboard —
// 班级、宿舍、自由组队 competing on recycling volume. Those are hundreds of
// ordinary users. The competition core team is a different thing entirely:
// 5–15 people (plus 指导教师) who build and operate the platform, most of whom
// may barely appear in the recycling data at all.
//
// Folding one into the other would produce exactly the kind of number a
// reviewer catches: "你们团队 300 人?" — so they stay separate tables.
//
// Every descriptive field is nullable-by-default (empty string). An unfilled
// 学院/专业 is reported as「未登记」rather than guessed or silently dropped:
// an incomplete roster is a fixable problem, a fabricated one is fatal.
type ProjectMember struct {
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`

	// Name is the member's display name as it will appear in the 申报书.
	Name string `gorm:"column:name;type:varchar(64);not null" json:"name"`

	// College / Major / Grade drive the 多学科交叉 and 专业结构 analysis that
	// 教育维度 and 团队维度 both ask about. Empty means「未登记」, never "unknown
	// discipline" — the two are reported differently.
	College string `gorm:"column:college;type:varchar(100);not null;default:''" json:"college"`
	Major   string `gorm:"column:major;type:varchar(100);not null;default:''" json:"major"`
	Grade   string `gorm:"column:grade;type:varchar(32);not null;default:''" json:"grade"`

	// ProjectRole is the division of labour inside the project, not a platform
	// permission. Suggested values: TECH / OPERATION / DESIGN / RESEARCH /
	// BIZ / ADVISOR. Free-form on purpose — every team splits work differently
	// and forcing an enum would push teams into lying about their structure.
	ProjectRole string `gorm:"column:project_role;type:varchar(32);not null;default:''" json:"project_role"`

	// IsAdvisor marks 指导教师. They are excluded from 学生参与人数 but included
	// in 团队结构, because the rules score 师生共创 separately from 育人成效.
	IsAdvisor bool `gorm:"column:is_advisor;type:boolean;not null;default:false" json:"is_advisor"`

	// UserID optionally links the member to a platform account. When present,
	// the talent report can attach *verifiable* activity evidence (admin
	// operations from audit_logs, recycling records). When absent the member
	// is reported as「未关联平台账号」— explicitly NOT as "没有投入".
	UserID *uint64 `gorm:"column:user_id;type:bigint unsigned;index" json:"user_id"`

	// JoinedAt is when the member joined the *project* (not the platform).
	JoinedAt time.Time `gorm:"column:joined_at;autoCreateTime" json:"joined_at"`

	// Status ACTIVE/INACTIVE. Members who left are kept (not deleted) so the
	// roster stays auditable across submission rounds.
	Status string `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"`

	// Note carries offline contributions the platform cannot observe —
	// 线下调研、进社区宣讲、答辩准备. Reviewers explicitly reward 深入调研, and
	// the system must not imply that unrecorded work did not happen.
	Note string `gorm:"column:note;type:varchar(255);not null;default:''" json:"note"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (ProjectMember) TableName() string { return "project_members" }

// IsStudent reports whether the member counts toward 学生参与人数.
func (m *ProjectMember) IsStudent() bool { return !m.IsAdvisor }
