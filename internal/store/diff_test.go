package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDiff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t, ctx)

	now := time.Now().UTC()
	before := now.Add(-2 * time.Hour)
	after := now.Add(-30 * time.Minute)

	require.NoError(t, s.UpsertGuild(ctx, GuildRecord{ID: "g1", Name: "Guild", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: `{}`}))

	// Message created before the diff window
	require.NoError(t, s.UpsertMessage(ctx, MessageRecord{
		ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1",
		MessageType: 0, CreatedAt: before.Format(timeLayout),
		Content: "old message", NormalizedContent: "old message", RawJSON: `{}`,
	}))

	// Message created after the diff window
	require.NoError(t, s.UpsertMessage(ctx, MessageRecord{
		ID: "m2", GuildID: "g1", ChannelID: "c1", AuthorID: "u1",
		MessageType: 0, CreatedAt: after.Format(timeLayout),
		Content: "new message", NormalizedContent: "new message", RawJSON: `{}`,
	}))

	// Message edited after the diff window but created before
	require.NoError(t, s.UpsertMessage(ctx, MessageRecord{
		ID: "m3", GuildID: "g1", ChannelID: "c1", AuthorID: "u2",
		MessageType: 0, CreatedAt: before.Format(timeLayout), EditedAt: after.Format(timeLayout),
		Content: "edited message", NormalizedContent: "edited message", RawJSON: `{}`,
	}))

	// Mark a message as deleted
	require.NoError(t, s.MarkMessageDeleted(ctx, "g1", "c1", "m1", map[string]string{}))

	// Add a member
	require.NoError(t, s.UpsertMember(ctx, MemberRecord{
		GuildID: "g1", UserID: "u1", Username: "alice", RoleIDsJSON: `[]`, RawJSON: `{}`,
	}))

	// Add a thread channel
	require.NoError(t, s.UpsertChannel(ctx, ChannelRecord{
		ID: "t1", GuildID: "g1", Kind: "thread_public", Name: "my-thread", RawJSON: `{}`,
	}))

	sinceTime := now.Add(-1 * time.Hour)
	result, err := s.Diff(ctx, DiffOptions{Since: sinceTime})
	require.NoError(t, err)

	require.Equal(t, 1, result.NewMessages)
	require.Equal(t, 1, result.DeletedMessages)
	require.Equal(t, 1, result.EditedMessages)
	require.Equal(t, 1, result.NewMembers)
	require.True(t, result.NewChannels >= 0)
	require.True(t, result.NewThreads >= 0)
	require.NotEmpty(t, result.DeletedIDs)
	require.Contains(t, result.DeletedIDs, "m1")
}

func TestDiffGuildFilter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t, ctx)

	now := time.Now().UTC()
	after := now.Add(-30 * time.Minute)

	require.NoError(t, s.UpsertGuild(ctx, GuildRecord{ID: "g1", Name: "Guild1", RawJSON: `{}`}))
	require.NoError(t, s.UpsertGuild(ctx, GuildRecord{ID: "g2", Name: "Guild2", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, ChannelRecord{ID: "c1", GuildID: "g1", Kind: "text", Name: "general", RawJSON: `{}`}))
	require.NoError(t, s.UpsertChannel(ctx, ChannelRecord{ID: "c2", GuildID: "g2", Kind: "text", Name: "chat", RawJSON: `{}`}))

	require.NoError(t, s.UpsertMessage(ctx, MessageRecord{
		ID: "m1", GuildID: "g1", ChannelID: "c1", AuthorID: "u1",
		MessageType: 0, CreatedAt: after.Format(timeLayout),
		Content: "g1 msg", NormalizedContent: "g1 msg", RawJSON: `{}`,
	}))
	require.NoError(t, s.UpsertMessage(ctx, MessageRecord{
		ID: "m2", GuildID: "g2", ChannelID: "c2", AuthorID: "u2",
		MessageType: 0, CreatedAt: after.Format(timeLayout),
		Content: "g2 msg", NormalizedContent: "g2 msg", RawJSON: `{}`,
	}))

	sinceTime := now.Add(-1 * time.Hour)

	// Filter to g1 only
	result, err := s.Diff(ctx, DiffOptions{Since: sinceTime, GuildIDs: []string{"g1"}})
	require.NoError(t, err)
	require.Equal(t, 1, result.NewMessages)

	// Filter to g2 only
	result, err = s.Diff(ctx, DiffOptions{Since: sinceTime, GuildIDs: []string{"g2"}})
	require.NoError(t, err)
	require.Equal(t, 1, result.NewMessages)

	// No filter shows all
	result, err = s.Diff(ctx, DiffOptions{Since: sinceTime})
	require.NoError(t, err)
	require.Equal(t, 2, result.NewMessages)
}

func TestLastSyncTime(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t, ctx)

	// No sync state yet -> zero time
	lastSync, err := s.LastSyncTime(ctx)
	require.NoError(t, err)
	require.True(t, lastSync.IsZero())

	// Set sync state
	require.NoError(t, s.SetSyncState(ctx, "sync:last_success", time.Now().UTC().Format(time.RFC3339Nano)))

	lastSync, err = s.LastSyncTime(ctx)
	require.NoError(t, err)
	require.False(t, lastSync.IsZero())
}

func TestDiffGuildFilterHelper(t *testing.T) {
	t.Parallel()

	clause, args := diffGuildFilter("m.guild_id", nil)
	require.Equal(t, "", clause)
	require.Nil(t, args)

	clause, args = diffGuildFilter("m.guild_id", []string{"g1"})
	require.Contains(t, clause, "m.guild_id in")
	require.Equal(t, []any{"g1"}, args)

	clause, args = diffGuildFilter("guild_id", []string{"g1", "g2"})
	require.Contains(t, clause, "guild_id in")
	require.Len(t, args, 2)
}

func openTestStore(t *testing.T, ctx context.Context) *Store {
	t.Helper()
	dbPath := t.TempDir() + "/test.db"
	s, err := Open(ctx, dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}
