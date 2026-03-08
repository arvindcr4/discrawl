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

func setupExportTestDB(t *testing.T) (string, string) {
	t.Helper()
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

	baseTime := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
		ID: "m1", GuildID: "g1", ChannelID: "c1", ChannelName: "general",
		AuthorID: "u1", AuthorName: "Alice", MessageType: 0,
		CreatedAt:         baseTime.Format(time.RFC3339Nano),
		Content:           "Hello everyone!",
		NormalizedContent: "hello everyone",
		RawJSON:           `{"author":{"username":"alice"}}`,
	}))
	require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
		ID: "m2", GuildID: "g1", ChannelID: "c1", ChannelName: "general",
		AuthorID: "u2", AuthorName: "Bob", MessageType: 0,
		CreatedAt:         baseTime.Add(time.Minute).Format(time.RFC3339Nano),
		Content:           "Hey Alice, how are you?",
		NormalizedContent: "hey alice how are you",
		ReplyToMessageID:  "m1",
		RawJSON:           `{"author":{"username":"bob"}}`,
	}))
	require.NoError(t, s.UpsertMessage(ctx, store.MessageRecord{
		ID: "m3", GuildID: "g1", ChannelID: "c2", ChannelName: "random",
		AuthorID: "u1", AuthorName: "Alice", MessageType: 0,
		CreatedAt:         baseTime.Add(2 * time.Minute).Format(time.RFC3339Nano),
		Content:           "Check this out",
		NormalizedContent: "check this out",
		HasAttachments:    true,
		Pinned:            true,
		RawJSON:           `{"author":{"username":"alice"}}`,
	}))
	require.NoError(t, s.Close())

	return cfgPath, dir
}

func newExportRuntime(t *testing.T, cfgPath string) *runtime {
	t.Helper()
	return &runtime{
		ctx:        context.Background(),
		configPath: cfgPath,
		stdout:     &bytes.Buffer{},
		stderr:     &bytes.Buffer{},
		logger:     discardLogger(),
		now:        func() time.Time { return time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC) },
	}
}

func TestExportCSVStdout(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"csv", "--channel", "general", "--days", "30"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "message_id,guild_id,channel_id")
	require.Contains(t, out, "Hello everyone!")
	require.Contains(t, out, "Hey Alice")
	require.NotContains(t, out, "Check this out")
}

func TestExportCSVToFile(t *testing.T) {
	t.Parallel()
	cfgPath, dir := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)
	outFile := filepath.Join(dir, "export.csv")

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"csv", "--channel", "general", "--days", "30", "-o", outFile})
	}))

	data, err := os.ReadFile(outFile)
	require.NoError(t, err)
	require.Contains(t, string(data), "Hello everyone!")
}

func TestExportCSVFilterByAuthor(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"csv", "--author", "bob", "--days", "30"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "Hey Alice")
	require.NotContains(t, out, "Hello everyone!")
}

func TestExportCSVFilterByDateRange(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"csv", "--since", "2026-03-01T10:00:30Z", "--before", "2026-03-01T10:01:30Z"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "Hey Alice")
	require.NotContains(t, out, "Hello everyone!")
}

func TestExportJSON(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"json", "--channel", "general", "--days", "30"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, `"message_id"`)
	require.Contains(t, out, `"Hello everyone!"`)
	require.Contains(t, out, `"Hey Alice, how are you?"`)
}

func TestExportJSONEmpty(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"json", "--channel", "nonexistent", "--days", "30"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "[]")
}

func TestExportMarkdown(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"markdown", "--guild", "g1", "--days", "30", "--all"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "# #general")
	require.Contains(t, out, "# #random")
	require.Contains(t, out, "**Alice**")
	require.Contains(t, out, "**Bob**")
	require.Contains(t, out, "Hello everyone!")
	require.Contains(t, out, "(reply to m1)")
}

func TestExportMarkdownMdAlias(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"md", "--channel", "general", "--days", "30"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "# #general")
}

func TestExportMarkdownEmpty(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)
	rt := newExportRuntime(t, cfgPath)

	require.NoError(t, rt.withServices(false, func() error {
		return rt.runExport([]string{"markdown", "--channel", "nonexistent", "--days", "30"})
	}))
	out := rt.stdout.(*bytes.Buffer).String()
	require.Contains(t, out, "_No messages found._")
}

func TestExportValidationErrors(t *testing.T) {
	t.Parallel()

	rt := &runtime{stderr: &bytes.Buffer{}}
	rt.now = func() time.Time { return time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC) }

	require.Equal(t, 2, ExitCode(rt.runExport(nil)))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"xml"})))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"csv"})))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"csv", "--days", "-1"})))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"csv", "--days", "7", "--since", "2026-03-01T00:00:00Z"})))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"csv", "--since", "bad"})))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"csv", "--channel", "gen", "--before", "bad"})))
	require.Equal(t, 2, ExitCode(rt.runExport([]string{"csv", "--channel", "gen", "--limit", "-1"})))
}

func TestExportCSVIntegration(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)

	var out bytes.Buffer
	require.NoError(t, Run(context.Background(), []string{"--config", cfgPath, "export", "csv", "--channel", "general", "--days", "30"}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), "Hello everyone!")
}

func TestExportJSONIntegration(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)

	var out bytes.Buffer
	require.NoError(t, Run(context.Background(), []string{"--config", cfgPath, "export", "json", "--guild", "g1", "--days", "30", "--all"}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), `"Check this out"`)
}

func TestExportMarkdownIntegration(t *testing.T) {
	t.Parallel()
	cfgPath, _ := setupExportTestDB(t)

	var out bytes.Buffer
	require.NoError(t, Run(context.Background(), []string{"--config", cfgPath, "export", "md", "--channel", "random", "--days", "30"}, &out, &bytes.Buffer{}))
	require.Contains(t, out.String(), "# #random")
	require.Contains(t, out.String(), "Check this out")
}

func TestWriteCSV(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	rows := []store.MessageRow{
		{
			MessageID:      "m1",
			GuildID:        "g1",
			ChannelID:      "c1",
			ChannelName:    "general",
			AuthorID:       "u1",
			AuthorName:     "Alice",
			Content:        "hello, world",
			CreatedAt:      time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC),
			HasAttachments: true,
			Pinned:         false,
		},
	}
	require.NoError(t, writeCSV(&buf, rows))
	out := buf.String()
	require.Contains(t, out, "message_id,guild_id,channel_id")
	require.Contains(t, out, `"hello, world"`)
	require.Contains(t, out, "true")
}

func TestWriteMarkdownGrouping(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	rows := []store.MessageRow{
		{ChannelName: "b-channel", AuthorName: "Alice", Content: "msg1", CreatedAt: time.Unix(1, 0).UTC()},
		{ChannelName: "a-channel", AuthorName: "Bob", Content: "msg2", CreatedAt: time.Unix(2, 0).UTC()},
		{ChannelName: "b-channel", AuthorName: "Alice", Content: "msg3", CreatedAt: time.Unix(3, 0).UTC()},
	}
	require.NoError(t, writeMarkdown(&buf, rows))
	out := buf.String()
	aPos := bytes.Index([]byte(out), []byte("# #a-channel"))
	bPos := bytes.Index([]byte(out), []byte("# #b-channel"))
	require.Greater(t, bPos, aPos, "channels should be sorted alphabetically")
	require.Contains(t, out, "**Alice**")
	require.Contains(t, out, "**Bob**")
}

func TestBoolStr(t *testing.T) {
	t.Parallel()
	require.Equal(t, "true", boolStr(true))
	require.Equal(t, "false", boolStr(false))
}
