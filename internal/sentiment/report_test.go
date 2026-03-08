package sentiment

import (
	"testing"
	"time"
	"github.com/stretchr/testify/require"
)

func TestBuildReportEmpty(t *testing.T) {
	t.Parallel()
	report := BuildReport(nil, 5, "")
	require.Equal(t, 0, report.TotalMessages)
	require.Nil(t, report.ByChannel)
	require.Nil(t, report.OverTime)
	require.Nil(t, report.MostPositive)
	require.Nil(t, report.MostNegative)
}

func TestBuildReportChannelSentiment(t *testing.T) {
	t.Parallel()
	messages := []Message{
		{ChannelID: "c1", ChannelName: "general", Score: 0.5, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ChannelID: "c1", ChannelName: "general", Score: -0.5, CreatedAt: time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)},
		{ChannelID: "c2", ChannelName: "bugs", Score: -1.0, CreatedAt: time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)},
	}
	report := BuildReport(messages, 5, "")
	require.Equal(t, 3, report.TotalMessages)
	require.Len(t, report.ByChannel, 2)
	require.Equal(t, "c1", report.ByChannel[0].ChannelID)
	require.InDelta(t, 0.0, float64(report.ByChannel[0].AvgScore), 0.001)
	require.Equal(t, 2, report.ByChannel[0].MessageCount)
	require.Equal(t, "c2", report.ByChannel[1].ChannelID)
	require.InDelta(t, -1.0, float64(report.ByChannel[1].AvgScore), 0.001)
}

func TestBuildReportTimeBuckets(t *testing.T) {
	t.Parallel()
	messages := []Message{
		{ChannelID: "c1", Score: 0.5, CreatedAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)},
		{ChannelID: "c1", Score: 0.3, CreatedAt: time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)},
		{ChannelID: "c1", Score: -0.8, CreatedAt: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)},
	}
	report := BuildReport(messages, 5, "2006-01-02")
	require.Len(t, report.OverTime, 2)
	require.Equal(t, "2026-01-01", report.OverTime[0].Period)
	require.Equal(t, 2, report.OverTime[0].MessageCount)
	require.InDelta(t, 0.4, float64(report.OverTime[0].AvgScore), 0.001)
	require.Equal(t, "2026-01-02", report.OverTime[1].Period)
	require.Equal(t, 1, report.OverTime[1].MessageCount)
	require.InDelta(t, -0.8, float64(report.OverTime[1].AvgScore), 0.001)
}

func TestBuildReportHighlights(t *testing.T) {
	t.Parallel()
	messages := []Message{
		{MessageID: "m1", Score: 1.0, Content: "amazing"},
		{MessageID: "m2", Score: 0.8, Content: "great"},
		{MessageID: "m3", Score: 0.0, Content: "neutral"},
		{MessageID: "m4", Score: -0.5, Content: "bad"},
		{MessageID: "m5", Score: -1.0, Content: "terrible"},
	}
	report := BuildReport(messages, 2, "")
	require.Len(t, report.MostPositive, 2)
	require.Equal(t, "m1", report.MostPositive[0].MessageID)
	require.Equal(t, "m2", report.MostPositive[1].MessageID)
	require.Len(t, report.MostNegative, 2)
	require.Equal(t, "m5", report.MostNegative[0].MessageID)
	require.Equal(t, "m4", report.MostNegative[1].MessageID)
}

func TestBuildReportHighlightsExcludeNeutral(t *testing.T) {
	t.Parallel()
	messages := []Message{{MessageID: "m1", Score: 0.0, Content: "neutral only"}}
	report := BuildReport(messages, 5, "")
	require.Nil(t, report.MostPositive)
	require.Nil(t, report.MostNegative)
}

func TestOverallAvg(t *testing.T) {
	t.Parallel()
	messages := []Message{{Score: 1.0}, {Score: -1.0}, {Score: 0.5}}
	report := BuildReport(messages, 5, "")
	require.InDelta(t, 0.1667, float64(report.OverallAvg), 0.001)
}
