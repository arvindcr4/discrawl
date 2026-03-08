package sentiment

import (
	"sort"
	"time"
)

const defaultHighlightLimit = 5

func BuildReport(messages []Message, highlightLimit int, timeBucketFormat string) Report {
	if highlightLimit <= 0 {
		highlightLimit = defaultHighlightLimit
	}
	if timeBucketFormat == "" {
		timeBucketFormat = "2006-01-02"
	}
	report := Report{
		TotalMessages:    len(messages),
		HighlightLimit:   highlightLimit,
		TimeBucketFormat: timeBucketFormat,
	}
	if len(messages) == 0 {
		return report
	}
	report.ByChannel = buildChannelSentiment(messages)
	report.OverTime = buildTimeBuckets(messages, timeBucketFormat)
	report.MostPositive, report.MostNegative = buildHighlights(messages, highlightLimit)
	report.OverallAvg = computeOverallAvg(messages)
	return report
}

func buildChannelSentiment(messages []Message) []ChannelSentiment {
	type accumulator struct {
		name  string
		sum   float64
		count int
	}
	byChannel := map[string]*accumulator{}
	for _, m := range messages {
		acc, ok := byChannel[m.ChannelID]
		if !ok {
			acc = &accumulator{name: m.ChannelName}
			byChannel[m.ChannelID] = acc
		}
		acc.sum += float64(m.Score)
		acc.count++
	}
	result := make([]ChannelSentiment, 0, len(byChannel))
	for id, acc := range byChannel {
		avg := Score(0)
		if acc.count > 0 {
			avg = Score(acc.sum / float64(acc.count))
		}
		result = append(result, ChannelSentiment{
			ChannelID:    id,
			ChannelName:  acc.name,
			MessageCount: acc.count,
			AvgScore:     avg,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].AvgScore > result[j].AvgScore
	})
	return result
}

func buildTimeBuckets(messages []Message, format string) []TimeBucket {
	type accumulator struct {
		sum   float64
		count int
	}
	buckets := map[string]*accumulator{}
	var keys []string
	for _, m := range messages {
		key := formatTimeBucket(m.CreatedAt, format)
		acc, ok := buckets[key]
		if !ok {
			acc = &accumulator{}
			buckets[key] = acc
			keys = append(keys, key)
		}
		acc.sum += float64(m.Score)
		acc.count++
	}
	sort.Strings(keys)
	result := make([]TimeBucket, 0, len(keys))
	for _, key := range keys {
		acc := buckets[key]
		avg := Score(0)
		if acc.count > 0 {
			avg = Score(acc.sum / float64(acc.count))
		}
		result = append(result, TimeBucket{
			Period:       key,
			MessageCount: acc.count,
			AvgScore:     avg,
		})
	}
	return result
}

func buildHighlights(messages []Message, limit int) (positive, negative []Message) {
	sorted := make([]Message, len(messages))
	copy(sorted, messages)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Score != sorted[j].Score {
			return sorted[i].Score > sorted[j].Score
		}
		return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
	})
	for i := 0; i < limit && i < len(sorted); i++ {
		if sorted[i].Score > 0 {
			positive = append(positive, sorted[i])
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Score != sorted[j].Score {
			return sorted[i].Score < sorted[j].Score
		}
		return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
	})
	for i := 0; i < limit && i < len(sorted); i++ {
		if sorted[i].Score < 0 {
			negative = append(negative, sorted[i])
		}
	}
	return positive, negative
}

func computeOverallAvg(messages []Message) Score {
	if len(messages) == 0 {
		return 0
	}
	var sum float64
	for _, m := range messages {
		sum += float64(m.Score)
	}
	return Score(sum / float64(len(messages)))
}

func formatTimeBucket(t time.Time, format string) string {
	return t.UTC().Format(format)
}
