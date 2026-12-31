package saas

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReportStatusTransition_InvalidCurrent(t *testing.T) {
	ok, err := ReportStatusTransition("BOGUS", "DRAFT")
	require.False(t, ok)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid current status")
}

func TestReportStatusTransition_InvalidTarget(t *testing.T) {
	ok, err := ReportStatusTransition("DRAFT", "PUBLISHED")
	require.False(t, ok)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid transition")
}

func TestReportStatusTransition_AllowedEdges(t *testing.T) {
	edges := [][2]string{
		{"DRAFT", "DRAFT"},
		{"DRAFT", "VERIFIED"},
		{"VERIFIED", "DRAFT"},
		{"VERIFIED", "PUBLISHED"},
		{"PUBLISHED", "PUBLISHED"},
	}
	for _, e := range edges {
		ok, err := ReportStatusTransition(e[0], e[1])
		require.True(t, ok, "%s→%s 应允许", e[0], e[1])
		require.NoError(t, err)
	}
}

func TestDetermineQuotaStatus_Boundaries(t *testing.T) {
	cases := []struct {
		rate float64
		want string
	}{
		{-5, "OK"},
		{79, "OK"},
		{80, "WARNING"},
		{99, "WARNING"},
		{100, "EXCEEDED"},
		{120, "EXCEEDED"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, DetermineQuotaStatus(c.rate), "rate=%v", c.rate)
	}
}

func TestCalculateUtilizationRate_NonPositivePlanned(t *testing.T) {
	require.Equal(t, 0.0, CalculateUtilizationRate(50, -10))
	require.Equal(t, 0.0, CalculateUtilizationRate(50, 0))
}
