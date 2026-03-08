package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	s, err := Open(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAnalytics(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("skip in CI")
	}
	s := openTestStore(t)
	ctx := context.Background()

	if err := s.UpsertGuild(ctx, GuildRecord{ID: "g1", Name: "Test Guild"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertChannel(ctx, ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertChannel(ctx, ChannelRecord{ID: "c2", GuildID: "g1", Kind: "text", Name: "random"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertMember(ctx, MemberRecord{GuildID: "g1", UserID: "u1", Username: "alice", DisplayName: "Alice"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertMember(ctx, MemberRecord{GuildID: "g1", UserID: "u2", Username: "bob", DisplayName: "Bob"}); err != nil {
		t.Fatal(err)
	}

	reactJSON, _ := json.Marshal(map[string]any{
		"author":    map[string]string{"username": "alice", "global_name": "Alice"},
		"reactions": []map[string]any{{"emoji": map[string]string{"name": "thumbsup"}, "count": 5}},
	})
	noReactJSON, _ := json.Marshal(map[string]any{
		"author": map[string]string{"username": "bob", "global_name": "Bob"},
	})

	msgs := []MessageMutation{
		{Record: MessageRecord{ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-15T10:00:00Z", Content: "hello", NormalizedContent: "hello", RawJSON: string(reactJSON)}},
		{Record: MessageRecord{ID: "m2", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-15T14:00:00Z", Content: "world", NormalizedContent: "world", RawJSON: string(noReactJSON)}},
		{Record: MessageRecord{ID: "m3", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-16T10:00:00Z", Content: "test", NormalizedContent: "test", RawJSON: string(noReactJSON)}},
		{Record: MessageRecord{ID: "m4", GuildID: "g1", ChannelID: "c2", AuthorID: "u2", CreatedAt: "2024-01-15T10:00:00Z", Content: "hey", NormalizedContent: "hey", RawJSON: string(noReactJSON)}},
		{Record: MessageRecord{ID: "m5", GuildID: "g1", ChannelID: "c2", AuthorID: "u2", CreatedAt: "2024-01-16T14:00:00Z", Content: "sup", NormalizedContent: "sup", RawJSON: string(noReactJSON)}},
		{Record: MessageRecord{ID: "m6", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-17T10:00:00Z", Content: "four", NormalizedContent: "four", RawJSON: string(noReactJSON)}},
	}
	if err := s.UpsertMessages(ctx, msgs); err != nil {
		t.Fatal(err)
	}

	result, err := s.Analytics(ctx, AnalyticsOptions{})
	if err != nil {
		t.Fatalf("analytics: %v", err)
	}

	// Top users: u1 has 4, u2 has 2
	if len(result.TopUsers) != 2 {
		t.Fatalf("top users: got %d, want 2", len(result.TopUsers))
	}
	if result.TopUsers[0].AuthorID != "u1" || result.TopUsers[0].MessageCount != 4 {
		t.Errorf("top user 0: got %+v", result.TopUsers[0])
	}
	if result.TopUsers[0].AuthorName != "Alice" {
		t.Errorf("top user 0 name: got %q, want Alice", result.TopUsers[0].AuthorName)
	}

	// Channel activity: c1 has 4, c2 has 2
	if len(result.ChannelActivity) != 2 {
		t.Fatalf("channel activity: got %d, want 2", len(result.ChannelActivity))
	}
	if result.ChannelActivity[0].ChannelName != "general" || result.ChannelActivity[0].MessageCount != 4 {
		t.Errorf("channel 0: got %+v", result.ChannelActivity[0])
	}

	// Hourly activity
	if len(result.HourlyActivity) == 0 {
		t.Fatal("hourly activity empty")
	}

	// Daily activity
	if len(result.DailyActivity) == 0 {
		t.Fatal("daily activity empty")
	}
	for _, da := range result.DailyActivity {
		if da.DayName == "" {
			t.Errorf("day %d missing name", da.Day)
		}
	}

	// Top reacted: m1 has 5 reactions
	if len(result.TopReacted) != 1 {
		t.Fatalf("top reacted: got %d, want 1", len(result.TopReacted))
	}
	if result.TopReacted[0].MessageID != "m1" || result.TopReacted[0].ReactionCount != 5 {
		t.Errorf("top reacted 0: got %+v", result.TopReacted[0])
	}
}

func TestAnalyticsWithGuildFilter(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("skip in CI")
	}
	s := openTestStore(t)
	ctx := context.Background()

	if err := s.UpsertGuild(ctx, GuildRecord{ID: "g1", Name: "Guild 1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertGuild(ctx, GuildRecord{ID: "g2", Name: "Guild 2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertChannel(ctx, ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertChannel(ctx, ChannelRecord{ID: "c2", GuildID: "g2", Kind: "text", Name: "random"}); err != nil {
		t.Fatal(err)
	}

	noReact, _ := json.Marshal(map[string]any{
		"author": map[string]string{"username": "alice"},
	})

	msgs := []MessageMutation{
		{Record: MessageRecord{ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1", CreatedAt: "2024-01-15T10:00:00Z", Content: "g1 msg", NormalizedContent: "g1 msg", RawJSON: string(noReact)}},
		{Record: MessageRecord{ID: "m2", GuildID: "g2", ChannelID: "c2", AuthorID: "u1", CreatedAt: "2024-01-15T10:00:00Z", Content: "g2 msg", NormalizedContent: "g2 msg", RawJSON: string(noReact)}},
	}
	if err := s.UpsertMessages(ctx, msgs); err != nil {
		t.Fatal(err)
	}

	result, err := s.Analytics(ctx, AnalyticsOptions{GuildIDs: []string{"g1"}})
	if err != nil {
		t.Fatalf("analytics: %v", err)
	}
	if len(result.TopUsers) != 1 {
		t.Fatalf("top users: got %d, want 1", len(result.TopUsers))
	}
	if result.TopUsers[0].MessageCount != 1 {
		t.Errorf("top user msg count: got %d, want 1", result.TopUsers[0].MessageCount)
	}
	if len(result.ChannelActivity) != 1 {
		t.Fatalf("channels: got %d, want 1", len(result.ChannelActivity))
	}
	if result.ChannelActivity[0].ChannelName != "general" {
		t.Errorf("channel name: got %q, want general", result.ChannelActivity[0].ChannelName)
	}
}
