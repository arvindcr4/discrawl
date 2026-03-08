package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestListTopicMessages(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "discrawl.db"))
	require.NoError(t, err)
	defer func() { _ = s.Close() }()
	require.NoError(t, s.UpsertGuild(ctx, GuildRecord{ID: "g1", Name: "Guild", RawJSON: "{}"}))
	require.NoError(t, s.UpsertChannel(ctx, ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: "{}"}))
	require.NoError(t, s.UpsertChannel(ctx, ChannelRecord{ID: "c2", GuildID: "g1", Kind: "text", Name: "dev", RawJSON: "{}"}))
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	for _, msg := range []MessageRecord{
		{ID: "m1", GuildID: "g1", ChannelID: "c1", ChannelName: "general", AuthorID: "u1", AuthorName: "Alice", MessageType: 0, CreatedAt: now.Add(-1*time.Hour).Format(timeLayout), Content: "golang rocks", NormalizedContent: "golang rocks", RawJSON: "{}"},
		{ID: "m2", GuildID: "g1", ChannelID: "c2", ChannelName: "dev", AuthorID: "u2", AuthorName: "Bob", MessageType: 0, CreatedAt: now.Add(-2*time.Hour).Format(timeLayout), Content: "discord bots", NormalizedContent: "discord bots", RawJSON: "{}"},
		{ID: "m3", GuildID: "g1", ChannelID: "c1", ChannelName: "general", AuthorID: "u1", AuthorName: "Alice", MessageType: 0, CreatedAt: now.Add(-3*time.Hour).Format(timeLayout), Content: "", NormalizedContent: "", RawJSON: "{}"},
	} { require.NoError(t, s.UpsertMessage(ctx, msg)) }
	t.Run("all", func(t *testing.T) {
		r, err := s.ListTopicMessages(ctx, TopicOptions{GuildIDs: []string{"g1"}})
		require.NoError(t, err)
		require.Len(t, r, 2)
	})
	t.Run("channel", func(t *testing.T) {
		r, err := s.ListTopicMessages(ctx, TopicOptions{GuildIDs: []string{"g1"}, Channel: "dev"})
		require.NoError(t, err)
		require.Len(t, r, 1)
		require.Equal(t, "dev", r[0].ChannelName)
	})
	t.Run("since", func(t *testing.T) {
		r, err := s.ListTopicMessages(ctx, TopicOptions{GuildIDs: []string{"g1"}, Since: now.Add(-90*time.Minute)})
		require.NoError(t, err)
		require.Len(t, r, 1)
	})
	t.Run("limit", func(t *testing.T) {
		r, err := s.ListTopicMessages(ctx, TopicOptions{GuildIDs: []string{"g1"}, Limit: 1})
		require.NoError(t, err)
		require.Len(t, r, 1)
	})
	t.Run("before", func(t *testing.T) {
		r, err := s.ListTopicMessages(ctx, TopicOptions{GuildIDs: []string{"g1"}, Before: now.Add(-90*time.Minute)})
		require.NoError(t, err)
		require.Len(t, r, 1)
	})
}
