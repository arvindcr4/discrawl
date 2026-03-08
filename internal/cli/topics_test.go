package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/steipete/discrawl/internal/config"
	"github.com/steipete/discrawl/internal/store"
)

func TestTokenize(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, input string; want []string }{
		{"basic words", "hello world testing", []string{"hello", "world", "testing"}},
		{"filters stop words", "the quick brown fox and the lazy dog", []string{"quick", "brown", "fox", "lazy", "dog"}},
		{"filters short words", "I am a go dev", []string{"dev"}},
		{"lowercases", "Hello WORLD Testing", []string{"hello", "world", "testing"}},
		{"strips URLs", "check out https://example.com/path and http://foo.bar", []string{"check"}},
		{"punctuation", "hello, world! testing apps, building servers", []string{"hello", "world", "testing", "apps", "building", "servers"}},
		{"empty", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { t.Parallel(); require.Equal(t, tt.want, tokenize(tt.input)) })
	}
}

func TestIsStopWord(t *testing.T) {
	t.Parallel()
	require.True(t, isStopWord("the"))
	require.False(t, isStopWord("golang"))
}

func TestPeriodKey(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 3, 8, 14, 30, 0, 0, time.UTC)
	require.Equal(t, "2026-03-08", periodKey(ts, "day"))
	require.Equal(t, "2026-W10", periodKey(ts, "week"))
	require.Equal(t, "2026-03", periodKey(ts, "month"))
}

func TestExtractTopics(t *testing.T) {
	t.Parallel()
	msgs := []store.TopicMessage{
		{Content: "golang is great for building servers"},
		{Content: "golang concurrency patterns are awesome"},
		{Content: "building a discord bot with golang"},
		{Content: "discord bot testing strategies"},
	}
	results := extractTopics(msgs, 5)
	require.NotEmpty(t, results)
	require.Equal(t, "golang", results[0].Word)
	require.Equal(t, 3, results[0].Count)
}

func TestExtractTopicsByChannel(t *testing.T) {
	t.Parallel()
	msgs := []store.TopicMessage{
		{Content: "golang servers building", ChannelName: "general"},
		{Content: "discord bot golang", ChannelName: "dev"},
		{Content: "discord bot testing", ChannelName: "dev"},
	}
	results := extractTopicsByChannel(msgs, 5)
	var devResults []topicResult
	for _, r := range results { if r.ChannelName == "dev" { devResults = append(devResults, r) } }
	require.NotEmpty(t, devResults)
	require.Equal(t, "bot", devResults[0].Word)
	require.Equal(t, 2, devResults[0].Count)
}

func TestExtractTopicsByPeriod(t *testing.T) {
	t.Parallel()
	msgs := []store.TopicMessage{
		{Content: "golang servers", CreatedAt: time.Date(2026, 3, 8, 10, 0, 0, 0, time.UTC)},
		{Content: "golang testing", CreatedAt: time.Date(2026, 3, 8, 11, 0, 0, 0, time.UTC)},
		{Content: "discord bot", CreatedAt: time.Date(2026, 3, 7, 10, 0, 0, 0, time.UTC)},
	}
	results := extractTopicsByPeriod(msgs, "day", 5)
	var mar8 []topicResult
	for _, r := range results { if r.Period == "2026-03-08" { mar8 = append(mar8, r) } }
	require.NotEmpty(t, mar8)
	require.Equal(t, "golang", mar8[0].Word)
	require.Equal(t, 2, mar8[0].Count)
}

func TestPrintTopics(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	require.NoError(t, printTopics(&buf, []topicResult{{Word: "golang", Count: 5}}))
	require.Contains(t, buf.String(), "WORD")
	require.Contains(t, buf.String(), "golang")
	buf.Reset()
	require.NoError(t, printTopics(&buf, nil))
	require.Contains(t, buf.String(), "No topics found")
}

func TestPrintTopicsWithPeriod(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	require.NoError(t, printTopics(&buf, []topicResult{{Word: "golang", Count: 5, Period: "2026-03-08"}}))
	require.Contains(t, buf.String(), "PERIOD")
}

func TestPrintTopicsWithChannel(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	require.NoError(t, printTopics(&buf, []topicResult{{Word: "golang", Count: 5, ChannelName: "general"}}))
	require.Contains(t, buf.String(), "CHANNEL")
}

func TestPrintTopicsPlain(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	printTopicsPlain(&buf, []topicResult{{Word: "golang", Count: 5, ChannelName: "general", Period: "2026-03"}})
	require.Contains(t, buf.String(), "golang\t5\tgeneral\t2026-03")
}

func TestRunTopicsValidation(t *testing.T) {
	t.Parallel()
	rt := &runtime{stderr: &bytes.Buffer{}, now: func() time.Time { return time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC) }}
	require.Equal(t, 2, ExitCode(rt.runTopics([]string{"--days", "-1"})))
	require.Equal(t, 2, ExitCode(rt.runTopics([]string{"--days", "1", "--since", "2026-03-01T00:00:00Z"})))
	require.Equal(t, 2, ExitCode(rt.runTopics([]string{"--since", "bad"})))
	require.Equal(t, 2, ExitCode(rt.runTopics([]string{"--period", "nope", "--days", "7"})))
	require.Equal(t, 2, ExitCode(rt.runTopics([]string{})))
}

func TestRunTopicsIntegration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dbPath := filepath.Join(dir, "discrawl.db")
	cfg := config.Default()
	cfg.DBPath = dbPath
	cfg.DefaultGuildID = "g1"
	require.NoError(t, config.Write(cfgPath, cfg))
	s, err := store.Open(ctx, dbPath)
	require.NoError(t, err)
	require.NoError(t, s.UpsertGuild(ctx, store.GuildRecord{ID: "g1", Name: "Guild", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, store.ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, store.ChannelRecord{ID: "c2", GuildID: "g1", Kind: "text", Name: "dev", RawJSON: `{}`}))
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	for _, msg := range []store.MessageRecord{
		{ID: "m1", GuildID: "g1", ChannelID: "c1", ChannelName: "general", AuthorID: "u1", AuthorName: "Alice", MessageType: 0, CreatedAt: now.Add(-1*time.Hour).Format(time.RFC3339Nano), Content: "golang is awesome for building servers", NormalizedContent: "golang is awesome for building servers", RawJSON: `{}`},
		{ID: "m2", GuildID: "g1", ChannelID: "c1", ChannelName: "general", AuthorID: "u1", AuthorName: "Alice", MessageType: 0, CreatedAt: now.Add(-2*time.Hour).Format(time.RFC3339Nano), Content: "golang concurrency patterns rock", NormalizedContent: "golang concurrency patterns rock", RawJSON: `{}`},
		{ID: "m3", GuildID: "g1", ChannelID: "c2", ChannelName: "dev", AuthorID: "u2", AuthorName: "Bob", MessageType: 0, CreatedAt: now.Add(-3*time.Hour).Format(time.RFC3339Nano), Content: "discord bot development with golang", NormalizedContent: "discord bot development with golang", RawJSON: `{}`},
		{ID: "m4", GuildID: "g1", ChannelID: "c2", ChannelName: "dev", AuthorID: "u2", AuthorName: "Bob", MessageType: 0, CreatedAt: now.Add(-25*time.Hour).Format(time.RFC3339Nano), Content: "discord bot testing strategies", NormalizedContent: "discord bot testing strategies", RawJSON: `{}`},
	} { require.NoError(t, s.UpsertMessage(ctx, msg)) }
	require.NoError(t, s.Close())
	for _, tt := range []struct{ name string; args []string; want string }{
		{"basic", []string{"--config", cfgPath, "topics", "--days", "7"}, "golang"},
		{"by-channel", []string{"--config", cfgPath, "topics", "--days", "7", "--by-channel"}, "CHANNEL"},
		{"period-day", []string{"--config", cfgPath, "topics", "--days", "7", "--period", "day"}, "PERIOD"},
		{"period-month", []string{"--config", cfgPath, "topics", "--days", "30", "--period", "month"}, "2026-03"},
		{"channel-filter", []string{"--config", cfgPath, "topics", "--channel", "dev", "--days", "7"}, "discord"},
		{"json", []string{"--config", cfgPath, "--json", "topics", "--days", "7"}, `"word"`},
		{"plain", []string{"--config", cfgPath, "--plain", "topics", "--days", "7"}, "golang"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			require.NoError(t, Run(ctx, tt.args, &out, &bytes.Buffer{}))
			require.Contains(t, out.String(), tt.want)
		})
	}
}

func TestTopResultsFromCountsSortOrder(t *testing.T) {
	t.Parallel()
	results := topResultsFromCounts(map[string]int{"alpha": 3, "beta": 5, "gamma": 5, "delta": 1, "epsilon": 3}, 4, "", "")
	require.Len(t, results, 4)
	require.Equal(t, "beta", results[0].Word)
	require.Equal(t, "gamma", results[1].Word)
	require.Equal(t, "alpha", results[2].Word)
	require.Equal(t, "epsilon", results[3].Word)
}

func TestExtractTopicsEmpty(t *testing.T) {
	t.Parallel()
	require.Empty(t, extractTopics(nil, 10))
}
