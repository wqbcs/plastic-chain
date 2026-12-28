package handler

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// materialSourceOf 是核验员判断「要不要加验这袋料」的唯一依据，两分支都必须锁死：
// 有识别证据才允许说 AI，任何缺失（NULL / 未提交 ai_confidence）一律落到 CLAIMED。
func TestMaterialSourceOf(t *testing.T) {
	ai := 0.93
	cases := []struct {
		name string
		conf *float64
		want string
	}{
		{"有识别置信度 -> AI", &ai, "AI"},
		{"零置信度也算有证据 -> AI", ptrFloat(0), "AI"},
		{"无识别置信度 -> CLAIMED", nil, "CLAIMED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, materialSourceOf(tc.conf))
		})
	}
}

func ptrFloat(v float64) *float64 { return &v }
