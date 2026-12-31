package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRound4(t *testing.T) {
	assert.InDelta(t, 1.2346, round4(1.234567), 1e-9)
	assert.InDelta(t, 0.0001, round4(0.00012), 1e-9)
	assert.InDelta(t, 5, round4(5.0), 1e-9)
}

func TestTrimFloat(t *testing.T) {
	assert.Equal(t, "12.5", trimFloat(12.50))
	assert.Equal(t, "3", trimFloat(3.00))
	assert.Equal(t, "0.4", trimFloat(0.40))
	assert.Equal(t, "7", trimFloat(7))
}

func TestLabelOr(t *testing.T) {
	m := map[string]string{"a": "甲"}
	assert.Equal(t, "甲", labelOr(m, "a", "兜底"))
	assert.Equal(t, "兜底", labelOr(m, "b", "兜底"))
}

func TestFirstNonEmpty(t *testing.T) {
	assert.Equal(t, " x ", firstNonEmpty("", " x ", "y"))
	assert.Equal(t, "首值", firstNonEmpty("首值", "次值"))
	assert.Equal(t, "", firstNonEmpty("   ", "\t"))
}

func TestMax1(t *testing.T) {
	assert.Equal(t, 1.0, max1(0.5))
	assert.Equal(t, 1.0, max1(-2))
	assert.Equal(t, 3.7, max1(3.7))
	assert.Equal(t, 1.0, max1(1))
}

func TestParseUintOrZero(t *testing.T) {
	v, err := parseUintOrZero("42")
	assert.NoError(t, err)
	assert.Equal(t, uint64(42), v)

	_, err = parseUintOrZero("  ")
	assert.Error(t, err)

	_, err = parseUintOrZero("abc")
	assert.Error(t, err)
}

func TestValidShareChannel(t *testing.T) {
	for _, ch := range []string{"wechat", "moments", "qzone", "link"} {
		assert.True(t, validShareChannel(ch), ch)
	}
	for _, ch := range []string{"", "weibo", "douyin"} {
		assert.False(t, validShareChannel(ch), ch)
	}
}
