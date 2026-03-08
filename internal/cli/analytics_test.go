package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steipete/discrawl/internal/store"
)

func TestRunAnalytics(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("skip in CI")
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	cfgPath := filepath.Join(dir, "config.toml")
	_ = os.WriteFile(cfgPath, []byte(`db_path = "`+dbPath+`"`+"\n"), 0644)

	ctx := context.Background()
	s, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	_ = s.UpsertGuild(ctx, store.GuildRecord{ID: "g1", Name: "Test"})
	_ = s.UpsertChannel(ctx, store.ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general"})
	_ = s.UpsertMember(ctx, store.MemberRecord{GuildID: "g1", UserID: "u1", Username: "alice", DisplayName: "Alice"})

	reactJSON, _ := json.Marshal(map[string]any{
		"author":    map[string]string{"username": "alice", "global_name": "Alice"},
		"reactions": []map[string]any{{"emoji": map[string]string{"name": "fire"}, "count": 3}},
	})
	noReact, _ := json.Marshal(map[string]any{
		"author": map[string]string{"username": "alice", "global_name": "Alice"},
	})
	_ = s.UpsertMessages(ctx, []store.MessageMutation{
		{Record: store.MessageRecord{ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-15T10:00:00Z", Content: "hello", NormalizedContent: "hello", RawJSON: string(reactJSON)}},
		{Record: store.MessageRecord{ID: "m2", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-15T14:00:00Z", Content: "world", NormalizedContent: "world", RawJSON: string(noReact)}},
	})

	_ = s.Close()

	// Human output
	var stdout, stderr bytes.Buffer
	err = Run(ctx, []string{"-config", cfgPath, "analytics"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run analytics: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Top Active Users") {
		t.Errorf("missing Top Active Users header in:\n%s", out)
	}
	if !strings.Contains(out, "Alice") {
		t.Errorf("missing Alice in:\n%s", out)
	}
	if !strings.Contains(out, "general") {
		t.Errorf("missing channel name in:\n%s", out)
	}
	if !strings.Contains(out, "Most Reacted") {
		t.Errorf("missing Most Reacted header in:\n%s", out)
	}

	// JSON output
	stdout.Reset()
	stderr.Reset()
	err = Run(ctx, []string{"-config", cfgPath, "-json", "analytics"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run analytics json: %v", err)
	}
	var result store.Analytics
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if len(result.TopUsers) == 0 {
		t.Error("json: no top users")
	}
}

func TestRunAnalyticsValidation(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("skip in CI")
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	cfgPath := filepath.Join(dir, "config.toml")
	_ = os.WriteFile(cfgPath, []byte(`db_path = "`+dbPath+`"`+"\n"), 0644)

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"-config", cfgPath, "analytics", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for extra args")
	}
	if ExitCode(err) != 2 {
		t.Errorf("exit code: got %d, want 2", ExitCode(err))
	}
}

func TestRunAnalyticsWithGuildFlag(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("skip in CI")
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	cfgPath := filepath.Join(dir, "config.toml")
	_ = os.WriteFile(cfgPath, []byte(`db_path = "`+dbPath+`"`+"\n"), 0644)

	ctx := context.Background()
	s, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	_ = s.UpsertGuild(ctx, store.GuildRecord{ID: "g1", Name: "Guild 1"})
	_ = s.UpsertGuild(ctx, store.GuildRecord{ID: "g2", Name: "Guild 2"})
	_ = s.UpsertChannel(ctx, store.ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general"})
	_ = s.UpsertChannel(ctx, store.ChannelRecord{ID: "c2", GuildID: "g2", Kind: "text", Name: "random"})

	noReact, _ := json.Marshal(map[string]any{
		"author": map[string]string{"username": "alice"},
	})
	_ = s.UpsertMessages(ctx, []store.MessageMutation{
		{Record: store.MessageRecord{ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-15T10:00:00Z", Content: "g1", NormalizedContent: "g1", RawJSON: string(noReact)}},
		{Record: store.MessageRecord{ID: "m2", GuildID: "g2", ChannelID: "c2", AuthorID: "u1", CreatedAt: "2024-01-15T10:00:00Z", Content: "g2", NormalizedContent: "g2", RawJSON: string(noReact)}},
	})

	_ = s.Close()

	var stdout, stderr bytes.Buffer
	err = Run(ctx, []string{"-config", cfgPath, "-json", "analytics", "-guild", "g1"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run analytics: %v", err)
	}
	var result store.Analytics
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(result.TopUsers) != 1 {
		t.Fatalf("top users: got %d, want 1", len(result.TopUsers))
	}
	// No member record for this guild, so name falls through to json_extract author.username
	if result.TopUsers[0].AuthorName != "alice" {
		t.Errorf("author name: got %q, want alice", result.TopUsers[0].AuthorName)
	}
	if len(result.ChannelActivity) != 1 {
		t.Fatalf("channels: got %d, want 1", len(result.ChannelActivity))
	}
	if result.ChannelActivity[0].ChannelName != "general" {
		t.Errorf("channel: got %q, want general", result.ChannelActivity[0].ChannelName)
	}
}
