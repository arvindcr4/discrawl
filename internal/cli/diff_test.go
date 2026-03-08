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

func TestRunDiffWithSince(t *testing.T) {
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
	require.NoError(t, s.UpsertGuild(ctx, store.GuildRecord{ID: "g1", Name: "Guild", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, store.ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: `{}`}))
	require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
		ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1",
		MessageType: 0, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Content: "hello world", NormalizedContent: "hello world", RawJSON: `{}`,
	}))
	require.NoError(t, s.Close())

	var out bytes.Buffer
	require.NoError(t, Run(ctx, []string{
		"--config", cfgPath, "diff", "--since", "2020-01-01T00:00:00Z",
	}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), "new_messages=1")
}

func TestRunDiffWithDays(t *testing.T) {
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
	require.NoError(t, s.UpsertGuild(ctx, store.GuildRecord{ID: "g1", Name: "Guild", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, store.ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: `{}`}))
	require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
		ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1",
		MessageType: 0, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Content: "recent", NormalizedContent: "recent", RawJSON: `{}`,
	}))
	require.NoError(t, s.Close())

	var out bytes.Buffer
	require.NoError(t, Run(ctx, []string{
		"--config", cfgPath, "diff", "--days", "7",
	}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), "new_messages=1")
}

func TestRunDiffJSON(t *testing.T) {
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

	var out bytes.Buffer
	require.NoError(t, Run(ctx, []string{
		"--json", "--config", cfgPath, "diff", "--since", "2020-01-01T00:00:00Z",
	}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), "\"new_messages\"")
}

func TestRunDiffValidation(t *testing.T) {
	t.Parallel()

	rt := &runtime{stderr: &bytes.Buffer{}}
	rt.now = func() time.Time { return time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC) }

	require.Equal(t, 2, ExitCode(rt.runDiff([]string{"--days", "-1"})))
	require.Equal(t, 2, ExitCode(rt.runDiff([]string{"--days", "1", "--since", "2026-03-01T00:00:00Z"})))
	require.Equal(t, 2, ExitCode(rt.runDiff([]string{"--since", "bad"})))
	require.Equal(t, 2, ExitCode(rt.runDiff([]string{"extra"})))
}

func TestRunDiffNoSyncNoFlags(t *testing.T) {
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

	err = Run(ctx, []string{"--config", cfgPath, "diff"}, &bytes.Buffer{}, &bytes.Buffer{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "no previous sync found")
}

func TestRunDiffUsesLastSync(t *testing.T) {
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
	require.NoError(t, s.SetSyncState(ctx, "sync:last_success", time.Now().UTC().Add(-1*time.Hour).Format(time.RFC3339Nano)))
	require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
		ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1",
		MessageType: 0, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Content: "hello", NormalizedContent: "hello", RawJSON: `{}`,
	}))
	require.NoError(t, s.Close())

	var out bytes.Buffer
	require.NoError(t, Run(ctx, []string{"--config", cfgPath, "diff"}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), "new_messages=1")
}

func TestPrintDiffHuman(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	result := store.DiffResult{
		Since:       time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NewMessages: 5, DeletedMessages: 2, EditedMessages: 1,
		NewMembers: 3, NewChannels: 1, NewThreads: 2,
		TopChannels: []store.DiffChannelSum{{ChannelID: "c1", ChannelName: "general", Count: 5}},
		TopAuthors:  []store.DiffAuthorSum{{AuthorID: "u1", AuthorName: "alice", Count: 3}},
		DeletedIDs:  []string{"m10", "m11"},
		JoinedMembers: []store.MemberRow{{GuildID: "g1", UserID: "u1", Username: "alice"}},
		CreatedChannels: []store.ChannelRow{{ID: "c2", GuildID: "g1", Kind: "text", Name: "new-channel"}},
	}
	require.NoError(t, printDiffHuman(&buf, result))
	out := buf.String()
	require.Contains(t, out, "new_messages=5")
	require.Contains(t, out, "deleted_messages=2")
	require.Contains(t, out, "general")
	require.Contains(t, out, "alice")
	require.Contains(t, out, "m10")
	require.Contains(t, out, "new-channel")
}
