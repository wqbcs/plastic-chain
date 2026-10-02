package crypto

import (
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestMaskPhone(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"standard", "13812345678", "138****5678"},
		{"short", "123", "123"},
		{"exactly_7", "1234567", "123****4567"}, // 7 chars: 3+4=7, so phone[:3]="123", phone[3:]="4567"
		{"empty", "", ""},
		{"ascii_only", "13800138000", "138****8000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskPhone(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMaskStudentID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"standard", "2026012301", "20****01"},
		{"short", "123", "123"},
		{"exactly_6", "123456", "12****56"},
		{"empty", "", ""},
		{"numeric", "2023001234", "20****34"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskStudentID(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMaskName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"ascii_two", "Jo", "J*"},
		{"ascii_single", "J", "J"},
		{"empty", "", ""},
		{"chinese_two_bytes", "AB", "A*"},           // ASCII works correctly
		{"chinese_name", "张三", "张*"},                // Fixed: proper UTF-8 handling
		{"chinese_name_three", "张三丰", "张**"},        // Fixed: proper UTF-8 handling
		{"mixed_chinese_english", "张John", "张****"}, // Mixed: 6 runes → 1 keep + 5 mask
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMaskName_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// Emoji - grapheme cluster (1 rune in Go)
		{"emoji_single", "😀", "😀"},
		{"emoji_two", "😀😁", "😀*"},
		// Mixed Chinese + English
		{"chinese_with_emoji", "张三😀", "张**"}, // 3 runes → 1 keep + 2 mask
		{"mixed_cn_en", "张John", "张****"},
		{"mixed_en_cn", "John张", "J****"},
		// Very long name: 1 Chinese + 20 ASCII = 21 runes → 1 keep + 20 mask
		{"long_chinese", "张AAAAAAAAAAAAAAAAAAAAA", "张*********************"},
		// Single char
		{"single_chinese", "张", "张"},
		{"single_emoji", "😀", "😀"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskName(tt.input)
			assert.Equal(t, tt.expected, result)
			// Critical: result must be valid UTF-8
			assert.True(t, utf8.ValidString(result), "MaskName(%q) produced invalid UTF-8: %q", tt.input, result)
		})
	}
}

func TestMaskAddress(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"short", "北京", "北京"},
		{"empty", "", ""},
		// Chinese address with multi-byte chars - 20 chars = 60 bytes
		// Fixed: proper UTF-8 handling with rune slicing
		{"chinese_long", "广东省深圳市南山区科技园南区腾讯大厦10层", "广东省深圳市南山区科技园南区腾讯大厦1***室"},
		// ASCII address
		{"ascii_10", "1234567890", "12345678***室"}, // 10 runes: keep 8 + "***室"
		{"ascii_short", "12345", "12345"},          // Less than 10 runes
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskAddress(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMaskAddress_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// Very long address with mixed content
		{"long_mixed", "广东省深圳市南山区科技园南区腾讯大厦10层A座1001室", "广东省深圳市南山区科技园南区腾讯大厦10层A座100***室"},
		// Short ASCII
		{"short_ascii", "123", "123"},
		// Exactly 10 runes
		{"exactly_10", "1234567890", "12345678***室"},
		// 9 runes (below threshold)
		{"nine_runes", "123456789", "123456789"},
		// Pure ASCII long: 20 runes → keep 18
		{"ascii_long", "12345678901234567890", "123456789012345678***室"},
		// Empty
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskAddress(tt.input)
			assert.Equal(t, tt.expected, result)
			assert.True(t, utf8.ValidString(result), "MaskAddress(%q) produced invalid UTF-8: %q", tt.input, result)
		})
	}
}

// TestMaskName_UTF8Invariant verifies the core security fix:
// MaskName must never produce invalid UTF-8.
func TestMaskName_UTF8Invariant(t *testing.T) {
	inputs := []string{
		"张三",
		"张John",
		"😀😁😂",
		"",
		"J",
		"AB",
	}
	for _, in := range inputs {
		result := MaskName(in)
		assert.True(t, utf8.ValidString(result), "MaskName(%q) = %q must be valid UTF-8", in, result)
	}
}
