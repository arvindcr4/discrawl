package store

import (
	"context"
	"strings"
	"time"
)

type TopicOptions struct {
	GuildIDs []string
	Channel  string
	Since    time.Time
	Before   time.Time
	Limit    int
}

type TopicMessage struct {
	Content     string
	ChannelName string
	CreatedAt   time.Time
}

func (s *Store) ListTopicMessages(ctx context.Context, opts TopicOptions) ([]TopicMessage, error) {
	args := []any{}
	clauses := []string{"trim(coalesce(m.normalized_content, '')) <> ''"}
	if len(opts.GuildIDs) > 0 {
		clauses = append(clauses, "m.guild_id in ("+placeholders(len(opts.GuildIDs))+")")
		for _, guildID := range opts.GuildIDs { args = append(args, guildID) }
	}
	if channel := normalizeChannelFilter(opts.Channel); channel != "" {
		clauses = append(clauses, "(m.channel_id = ? or c.name = ? or c.name like ?)")
		args = append(args, channel, channel, "%"+channel+"%")
	}
	if !opts.Since.IsZero() {
		clauses = append(clauses, "m.created_at >= ?")
		args = append(args, opts.Since.UTC().Format(timeLayout))
	}
	if !opts.Before.IsZero() {
		clauses = append(clauses, "m.created_at < ?")
		args = append(args, opts.Before.UTC().Format(timeLayout))
	}
	query := "select m.normalized_content, coalesce(c.name, ''), m.created_at from messages m left join channels c on c.id = m.channel_id where " + strings.Join(clauses, " and ") + " order by m.created_at desc"
	if opts.Limit > 0 {
		query += " limit ?"
		args = append(args, opts.Limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil { return nil, err }
	defer func() { _ = rows.Close() }()
	var out []TopicMessage
	for rows.Next() {
		var msg TopicMessage
		var created string
		if err := rows.Scan(&msg.Content, &msg.ChannelName, &created); err != nil { return nil, err }
		msg.CreatedAt = parseTime(created)
		out = append(out, msg)
	}
	return out, rows.Err()
}
