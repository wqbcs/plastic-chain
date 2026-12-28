package handler

import (
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
)

// RecoveryPointPublicWithDist 是「C 端点位视图 + 距离」的响应体裁。
//
// 距离保持指针是为了守住既有契约：没有调用方坐标时 distance_m 必须是 null，
// 不能是 0 —— 0 会被前端排到第一位，变成「就在你脚下」的假信息。
// （见 map_handler.GetNearby 的注释：曾经用 (0,0) 兜底，结果每个人都看到 11126 km。）
type RecoveryPointPublicWithDist struct {
	model.RecoveryPointPublic
	DistanceM *float64 `json:"distance_m"`
}

// publicPoints 把内部点位批量降级成 C 端视图（丢弃 contact_phone / manager_user_id）。
func publicPoints(points []model.RecoveryPoint) []model.RecoveryPointPublic {
	out := make([]model.RecoveryPointPublic, 0, len(points))
	for _, p := range points {
		out = append(out, p.Public())
	}
	return out
}

// publicPointsWithDist 同上，但保留 Go 端算出的距离。
func publicPointsWithDist(points []service.RecoveryPointWithDist) []RecoveryPointPublicWithDist {
	out := make([]RecoveryPointPublicWithDist, 0, len(points))
	for _, p := range points {
		out = append(out, RecoveryPointPublicWithDist{
			RecoveryPointPublic: p.RecoveryPoint.Public(),
			DistanceM:           p.DistanceM,
		})
	}
	return out
}
