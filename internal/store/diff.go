package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// DiffOptions controls the scope of a diff query.
type DiffOptions struct {
	Since    time.Time
	GuildIDs []string
}

// DiffResult holds the full diff between two sync points.
type DiffResult struct {
	Since           time.Time        `json:"since"`
	NewMessages     int              `json:"new_messages"`
	DeletedMessages int              `json:"deleted_messages"`
	EditedMessages  int              `json:"edited_messages"`
	NewMembers      int              `json:"new_members"`
	NewChannels     int              `json:"new_channels"`
	NewThreads      int              `json:"new_threads"`
	TopChannels     []DiffChannelSum `json:"top_channels,omitempty"`
	TopAuthors      []DiffAuthorSum  `json:"top_authors,omitempty"`
	RecentMessages  []MessageRow     `json:"recent_messages,omitempty"`
	DeletedIDs      []string         `json:"deleted_ids,omitempty"`
	JoinedMembers   []MemberRow      `json:"joined_members,omitempty"`
	CreatedChannels []ChannelRow     `json:"created_channels,omitempty"`
}

// DiffChannelSum summarises new-message counts per channel.
type DiffChannelSum struct {
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Count       int    `json:"count"`
}

// DiffAuthorSum summarises new-message counts per author.
type DiffAuthorSum struct {
	AuthorID   string `json:"author_id"`
	AuthorName string `json:"author_name"`
	Count      int    `json:"count"`
}

// Diff returns the changes since the given point in time.
func (s *Store) Diff(ctx context.Context, opts DiffOptions) (DiffResult, error) {
	sinceStr := opts.Since.UTC().Format(timeLayout)
	result := DiffResult{Since: opts.Since}

	guildClause, guildArgs := diffGuildFilter("m.guild_id", opts.GuildIDs)
	channelGuildClause, channelGuildArgs := diffGuildFilter("guild_id", opts.GuildIDs)
	memberGuildClause, memberGuildArgs := diffGuildFilter("guild_id", opts.GuildIDs)

	// New messages
	args := append([]any{sinceStr}, guildArgs...)
	if err := s.db.QueryRowContext(ctx,
		"select count(*) from messages m where m.created_at >= ?"+guildClause, args...,
	).Scan(&result.NewMessages); err != nil {
		return DiffResult{}, err
	}

	// Deleted messages
	args = append([]any{sinceStr}, guildArgs...)
	if err := s.db.QueryRowContext(ctx,
		"select count(*) from messages m where m.deleted_at >= ?"+guildClause, args...,
	).Scan(&result.DeletedMessages); err != nil {
		return DiffResult{}, err
	}

	// Edited (but not new) messages
	args = append([]any{sinceStr, sinceStr}, guildArgs...)
	if err := s.db.QueryRowContext(ctx,
		"select count(*) from messages m where m.edited_at >= ? and m.created_at < ?"+guildClause, args...,
	).Scan(&result.EditedMessages); err != nil {
		return DiffResult{}, err
	}

	// New members
	args = append([]any{sinceStr}, memberGuildArgs...)
	if err := s.db.QueryRowContext(ctx,
		"select count(*) from members where updated_at >= ?"+memberGuildClause, args...,
	).Scan(&result.NewMembers); err != nil {
		return DiffResult{}, err
	}

	// New channels (non-thread)
	args = append([]any{sinceStr}, channelGuildArgs...)
	if err := s.db.QueryRowContext(ctx,
		"select count(*) from channels where updated_at >= ? and kind not like 'thread_%'"+channelGuildClause, args...,
	).Scan(&result.NewChannels); err != nil {
		return DiffResult{}, err
	}

	// New threads
	args = append([]any{sinceStr}, channelGuildArgs...)
	if err := s.db.QueryRowContext(ctx,
		"select count(*) from channels where updated_at >= ? and kind like 'thread_%'"+channelGuildClause, args...,
	).Scan(&result.NewThreads); err != nil {
		return DiffResult{}, err
	}

	var err error
	result.TopChannels, err = s.diffTopChannels(ctx, sinceStr, guildArgs, guildClause)
	if err != nil {
		return DiffResult{}, err
	}
	result.TopAuthors, err = s.diffTopAuthors(ctx, sinceStr, guildArgs, guildClause)
	if err != nil {
		return DiffResult{}, err
	}
	result.RecentMessages, err = s.ListMessages(ctx, MessageListOptions{
		GuildIDs: opts.GuildIDs,
		Since:    opts.Since,
		Limit:    10,
	})
	if err != nil {
		return DiffResult{}, err
	}
	result.DeletedIDs, err = s.diffDeletedIDs(ctx, sinceStr, guildArgs, guildClause)
	if err != nil {
		return DiffResult{}, err
	}
	result.JoinedMembers, err = s.diffJoinedMembers(ctx, sinceStr, memberGuildArgs, memberGuildClause)
	if err != nil {
		return DiffResult{}, err
	}
	result.CreatedChannels, err = s.diffCreatedChannels(ctx, sinceStr, channelGuildArgs, channelGuildClause)
	if err != nil {
		return DiffResult{}, err
	}
	return result, nil
}

// LastSyncTime returns the timestamp of the last successful sync, or zero time.
func (s *Store) LastSyncTime(ctx context.Context) (time.Time, error) {
	var raw string
	err := s.db.QueryRowContext(ctx,
		"select updated_at from sync_state where scope = 'sync:last_success'",
	).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return time.Time{}, nil
		}
		return time.Time{}, nil
	}
	return parseTime(raw), nil
}

func (s *Store) diffTopChannels(ctx context.Context, sinceStr string, guildArgs []any, guildClause string) ([]DiffChannelSum, error) {
	args := append([]any{sinceStr}, guildArgs...)
	rows, err := s.db.QueryContext(ctx, ""+
		"select m.channel_id, coalesce(c.name, ''), count(*) as cnt "+
		"from messages m "+
		"left join channels c on c.id = m.channel_id "+
		"where m.created_at >= ?"+guildClause+" "+
		"group by m.channel_id "+
		"order by cnt desc "+
		"limit 10",
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []DiffChannelSum
	for rows.Next() {
		var row DiffChannelSum
		if err := rows.Scan(&row.ChannelID, &row.ChannelName, &row.Count); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) diffTopAuthors(ctx context.Context, sinceStr string, guildArgs []any, guildClause string) ([]DiffAuthorSum, error) {
	args := append([]any{sinceStr}, guildArgs...)
	rows, err := s.db.QueryContext(ctx, ""+
		"select coalesce(m.author_id, ''), coalesce("+
		"nullif(mem.display_name, ''), "+
		"nullif(mem.nick, ''), "+
		"nullif(mem.username, ''), "+
		"''"+
		"), count(*) as cnt "+
		"from messages m "+
		"left join members mem on mem.guild_id = m.guild_id and mem.user_id = m.author_id "+
		"where m.created_at >= ?"+guildClause+" "+
		"group by m.author_id "+
		"order by cnt desc "+
		"limit 10",
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []DiffAuthorSum
	for rows.Next() {
		var row DiffAuthorSum
		if err := rows.Scan(&row.AuthorID, &row.AuthorName, &row.Count); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) diffDeletedIDs(ctx context.Context, sinceStr string, guildArgs []any, guildClause string) ([]string, error) {
	args := append([]any{sinceStr}, guildArgs...)
	rows, err := s.db.QueryContext(ctx,
		"select m.id from messages m where m.deleted_at >= ?"+guildClause+" order by m.deleted_at desc limit 100",
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) diffJoinedMembers(ctx context.Context, sinceStr string, guildArgs []any, guildClause string) ([]MemberRow, error) {
	args := append([]any{sinceStr}, guildArgs...)
	rows, err := s.db.QueryContext(ctx, ""+
		"select guild_id, user_id, username, coalesce(global_name, ''), coalesce(display_name, ''), "+
		"coalesce(nick, ''), role_ids_json, bot, coalesce(joined_at, '') "+
		"from members "+
		"where updated_at >= ?"+guildClause+" "+
		"order by updated_at desc "+
		"limit 50",
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []MemberRow
	for rows.Next() {
		var row MemberRow
		var joined string
		if err := rows.Scan(&row.GuildID, &row.UserID, &row.Username, &row.GlobalName, &row.DisplayName, &row.Nick, &row.RoleIDsJSON, &row.Bot, &joined); err != nil {
			return nil, err
		}
		row.JoinedAt = parseTime(joined)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) diffCreatedChannels(ctx context.Context, sinceStr string, guildArgs []any, guildClause string) ([]ChannelRow, error) {
	args := append([]any{sinceStr}, guildArgs...)
	rows, err := s.db.QueryContext(ctx, ""+
		"select id, guild_id, coalesce(parent_id, ''), kind, name, coalesce(topic, ''), position, "+
		"is_nsfw, is_archived, is_locked, is_private_thread, coalesce(thread_parent_id, ''), coalesce(archive_timestamp, '') "+
		"from channels "+
		"where updated_at >= ?"+guildClause+" "+
		"order by updated_at desc "+
		"limit 50",
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ChannelRow
	for rows.Next() {
		var row ChannelRow
		var nsfw, archived, locked, priv int
		var archiveTS string
		if err := rows.Scan(&row.ID, &row.GuildID, &row.ParentID, &row.Kind, &row.Name, &row.Topic, &row.Position, &nsfw, &archived, &locked, &priv, &row.ThreadParentID, &archiveTS); err != nil {
			return nil, err
		}
		row.IsNSFW = nsfw == 1
		row.IsArchived = archived == 1
		row.IsLocked = locked == 1
		row.IsPrivateThread = priv == 1
		row.ArchiveTimestamp = parseTime(archiveTS)
		out = append(out, row)
	}
	return out, rows.Err()
}

func diffGuildFilter(column string, guildIDs []string) (string, []any) {
	if len(guildIDs) == 0 {
		return "", nil
	}
	ph := make([]string, len(guildIDs))
	args := make([]any, len(guildIDs))
	for i, id := range guildIDs {
		ph[i] = "?"
		args[i] = id
	}
	return " and " + column + " in (" + strings.Join(ph, ", ") + ")", args
}
