package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/steipete/discrawl/internal/config"
	"github.com/steipete/discrawl/internal/store"
)

func TestRunDashboard(t *testing.T) {
	t.Parallel()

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
	require.NoError(t, s.UpsertGuild(ctx, store.GuildRecord{ID: "g1", Name: "TestGuild", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, store.ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, store.ChannelRecord{ID: "c2", GuildID: "g1", Kind: "text", Name: "random", RawJSON: `{}`}))
	require.NoError(t, s.UpsertMember(ctx, store.MemberRecord{GuildID: "g1", UserID: "u1", Username: "alice", DisplayName: "Alice", RoleIDsJSON: `[]`, RawJSON: `{}`}))
	require.NoError(t, s.UpsertMember(ctx, store.MemberRecord{GuildID: "g1", UserID: "u2", Username: "bob", DisplayName: "Bob", RoleIDsJSON: `[]`, RawJSON: `{}`}))

	now := time.Now().UTC()
	for i := range 5 {
		require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
			ID:                "m" + string(rune('1'+i)),
			GuildID:           "g1",
			ChannelID:         "c1",
			ChannelName:       "general",
			AuthorID:          "u1",
			AuthorName:        "Alice",
			MessageType:       0,
			CreatedAt:         now.Add(-time.Duration(i) * time.Hour).Format(time.RFC3339Nano),
			Content:           "hello from alice " + string(rune('1'+i)),
			NormalizedContent: "hello from alice " + string(rune('1'+i)),
			RawJSON:           `{"author":{"username":"alice"}}`,
		}))
	}
	for i := range 3 {
		require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
			ID:                "n" + string(rune('1'+i)),
			GuildID:           "g1",
			ChannelID:         "c2",
			ChannelName:       "random",
			AuthorID:          "u2",
			AuthorName:        "Bob",
			MessageType:       0,
			CreatedAt:         now.Add(-time.Duration(i) * time.Hour).Format(time.RFC3339Nano),
			Content:           "hey from bob " + string(rune('1'+i)),
			NormalizedContent: "hey from bob " + string(rune('1'+i)),
			RawJSON:           `{"author":{"username":"bob"}}`,
		}))
	}
	require.NoError(t, s.Close())

	outFile := filepath.Join(dir, "out.html")
	var stdout bytes.Buffer
	err = Run(ctx, []string{"--config", cfgPath, "dashboard", "--output", outFile}, &stdout, &bytes.Buffer{})
	require.NoError(t, err)
	require.Contains(t, stdout.String(), "dashboard written to")

	content, err := os.ReadFile(outFile)
	require.NoError(t, err)
	html := string(content)
	require.Contains(t, html, "Discrawl Dashboard")
	require.Contains(t, html, "chart.js")
	require.Contains(t, html, "Chart(")
	require.Contains(t, html, "Top Contributors")
	require.Contains(t, html, "Channel Activity")
	require.Contains(t, html, "Recent Messages")
	require.Contains(t, html, "Alice")
	require.Contains(t, html, "Bob")
	require.Contains(t, html, "general")
	require.Contains(t, html, "random")
}

func TestRunDashboardDefaultOutput(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	dbPath := filepath.Join(dir, "discrawl.db")

	cfg := config.Default()
	cfg.DBPath = dbPath
	require.NoError(t, config.Write(cfgPath, cfg))

	s, err := store.Open(ctx, dbPath)
	require.NoError(t, err)
	require.NoError(t, s.Close())

	// Change to temp dir so default output file goes there.
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	defer func() { _ = os.Chdir(origDir) }()

	var stdout bytes.Buffer
	err = Run(ctx, []string{"--config", cfgPath, "dashboard"}, &stdout, &bytes.Buffer{})
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, "dashboard.html"))
	require.NoError(t, err)
}

func TestRunDashboardUsageError(t *testing.T) {
	t.Parallel()

	rt := &runtime{stderr: &bytes.Buffer{}}
	err := rt.runDashboard([]string{"extra-arg"})
	require.Equal(t, 2, ExitCode(err))
}

func TestRenderDashboardHTML(t *testing.T) {
	t.Parallel()

	data := store.DashboardData{
		GeneratedAt:   time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC),
		TotalMessages: 42,
		TotalMembers:  7,
		TotalChannels: 3,
		MessagesByDate: []store.DateCount{
			{Date: "2026-01-14", Count: 20},
			{Date: "2026-01-15", Count: 22},
		},
		TopContributors: []store.ContributorRow{
			{AuthorID: "u1", AuthorName: "Alice", MessageCount: 30},
			{AuthorID: "u2", AuthorName: "Bob", MessageCount: 12},
		},
		ChannelActivity: []store.ChannelActivityRow{
			{ChannelID: "c1", ChannelName: "general", MessageCount: 35},
			{ChannelID: "c2", ChannelName: "random", MessageCount: 7},
		},
		RecentMessages: []store.RecentMessageRow{
			{MessageID: "m1", ChannelName: "general", AuthorName: "Alice", Content: "hello world", CreatedAt: time.Date(2026, 1, 15, 11, 0, 0, 0, time.UTC)},
		},
	}

	html, err := renderDashboardHTML(data)
	require.NoError(t, err)
	require.Contains(t, html, "<!DOCTYPE html>")
	require.Contains(t, html, "42")
	require.Contains(t, html, "Alice")
	require.Contains(t, html, "hello world")
	require.Contains(t, html, "2026-01-14")
	require.Contains(t, html, "chart.umd.min.js")
}

func TestRenderDashboardHTMLEscapesContent(t *testing.T) {
	t.Parallel()

	data := store.DashboardData{
		GeneratedAt: time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC),
		TopContributors: []store.ContributorRow{
			{AuthorID: "u1", AuthorName: "<script>alert('xss')</script>", MessageCount: 1},
		},
		RecentMessages: []store.RecentMessageRow{
			{MessageID: "m1", ChannelName: "general", AuthorName: "User", Content: "<img src=x onerror=alert(1)>", CreatedAt: time.Date(2026, 1, 15, 11, 0, 0, 0, time.UTC)},
		},
	}

	html, err := renderDashboardHTML(data)
	require.NoError(t, err)
	require.NotContains(t, html, "<script>alert")
	require.NotContains(t, html, "<img src=x")
	require.Contains(t, html, "&lt;script&gt;")
}

func TestDashTruncate(t *testing.T) {
	t.Parallel()

	require.Equal(t, "abc", dashTruncate("abc", 10))
	require.Equal(t, "abcde...", dashTruncate("abcdefghij", 5))
	require.Equal(t, "", dashTruncate("", 5))
}

func TestExtractHelpers(t *testing.T) {
	t.Parallel()

	dates := []store.DateCount{
		{Date: "2026-01-01", Count: 10},
		{Date: "2026-01-02", Count: 20},
	}
	require.Equal(t, []string{"2026-01-01", "2026-01-02"}, extractDateLabels(dates))
	require.Equal(t, []int{10, 20}, extractDateCounts(dates))

	channels := []store.ChannelActivityRow{
		{ChannelID: "c1", ChannelName: "general", MessageCount: 100},
	}
	require.Equal(t, []string{"general"}, extractChannelLabels(channels))
	require.Equal(t, []int{100}, extractChannelCounts(channels))
}
