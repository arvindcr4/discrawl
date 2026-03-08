package store

import (
	"context"
	"fmt"
	"strings"
)

type AnalyticsOptions struct {
	GuildIDs []string
}

type ActiveUser struct {
	AuthorID     string `json:"author_id"`
	AuthorName   string `json:"author_name"`
	MessageCount int    `json:"message_count"`
}

type ChannelActivity struct {
	ChannelID    string `json:"channel_id"`
	ChannelName  string `json:"channel_name"`
	MessageCount int    `json:"message_count"`
}

type HourActivity struct {
	Hour         int `json:"hour"`
	MessageCount int `json:"message_count"`
}

type DayActivity struct {
	Day          int    `json:"day"`
	DayName      string `json:"day_name"`
	MessageCount int    `json:"message_count"`
}

type ReactedMessage struct {
	MessageID     string `json:"message_id"`
	ChannelName   string `json:"channel_name"`
	AuthorName    string `json:"author_name"`
	Content       string `json:"content"`
	ReactionCount int    `json:"reaction_count"`
}

type Analytics struct {
	TopUsers        []ActiveUser      `json:"top_users"`
	ChannelActivity []ChannelActivity `json:"channel_activity"`
	HourlyActivity  []HourActivity    `json:"hourly_activity"`
	DailyActivity   []DayActivity     `json:"daily_activity"`
	TopReacted      []ReactedMessage  `json:"top_reacted"`
}

func (s *Store) Analytics(ctx context.Context, opts AnalyticsOptions) (Analytics, error) {
	var result Analytics
	var err error
	result.TopUsers, err = s.topActiveUsers(ctx, opts)
	if err != nil {
		return Analytics{}, fmt.Errorf("top users: %w", err)
	}
	result.ChannelActivity, err = s.channelActivity(ctx, opts)
	if err != nil {
		return Analytics{}, fmt.Errorf("channel activity: %w", err)
	}
	result.HourlyActivity, err = s.hourlyActivity(ctx, opts)
	if err != nil {
		return Analytics{}, fmt.Errorf("hourly activity: %w", err)
	}
	result.DailyActivity, err = s.dailyActivity(ctx, opts)
	if err != nil {
		return Analytics{}, fmt.Errorf("daily activity: %w", err)
	}
	result.TopReacted, err = s.topReactedMessages(ctx, opts)
	if err != nil {
		return Analytics{}, fmt.Errorf("top reacted: %w", err)
	}
	return result, nil
}

func (s *Store) topActiveUsers(ctx context.Context, opts AnalyticsOptions) ([]ActiveUser, error) {
	args := []any{}
	where := analyticsGuildFilter("m", opts.GuildIDs, &args)
	query := `
		select
			coalesce(m.author_id, ''),
			coalesce(
				nullif(mem.display_name, ''),
				nullif(mem.nick, ''),
				nullif(mem.global_name, ''),
				nullif(mem.username, ''),
				nullif(json_extract(m.raw_json, '$.author.global_name'), ''),
				nullif(json_extract(m.raw_json, '$.author.username'), ''),
				m.author_id
			),
			count(*)
		from messages m
		left join members mem on mem.guild_id = m.guild_id and mem.user_id = m.author_id
		` + where + `
		group by m.author_id
		order by count(*) desc
		limit 10
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ActiveUser
	for rows.Next() {
		var row ActiveUser
		if err := rows.Scan(&row.AuthorID, &row.AuthorName, &row.MessageCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) channelActivity(ctx context.Context, opts AnalyticsOptions) ([]ChannelActivity, error) {
	args := []any{}
	where := analyticsGuildFilter("m", opts.GuildIDs, &args)
	query := `
		select m.channel_id, coalesce(c.name, m.channel_id), count(*)
		from messages m
		left join channels c on c.id = m.channel_id
		` + where + `
		group by m.channel_id
		order by count(*) desc
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ChannelActivity
	for rows.Next() {
		var row ChannelActivity
		if err := rows.Scan(&row.ChannelID, &row.ChannelName, &row.MessageCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) hourlyActivity(ctx context.Context, opts AnalyticsOptions) ([]HourActivity, error) {
	args := []any{}
	where := analyticsGuildFilter("m", opts.GuildIDs, &args)
	query := `
		select cast(strftime('%H', m.created_at) as integer), count(*)
		from messages m ` + where + `
		group by 1 order by 1
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []HourActivity
	for rows.Next() {
		var row HourActivity
		if err := rows.Scan(&row.Hour, &row.MessageCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) dailyActivity(ctx context.Context, opts AnalyticsOptions) ([]DayActivity, error) {
	args := []any{}
	where := analyticsGuildFilter("m", opts.GuildIDs, &args)
	dayNames := []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	query := `
		select cast(strftime('%w', m.created_at) as integer), count(*)
		from messages m ` + where + `
		group by 1 order by 1
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []DayActivity
	for rows.Next() {
		var row DayActivity
		if err := rows.Scan(&row.Day, &row.MessageCount); err != nil {
			return nil, err
		}
		if row.Day >= 0 && row.Day < len(dayNames) {
			row.DayName = dayNames[row.Day]
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) topReactedMessages(ctx context.Context, opts AnalyticsOptions) ([]ReactedMessage, error) {
	args := []any{}
	where := analyticsGuildFilter("m", opts.GuildIDs, &args)
	query := `
		select
			m.id,
			coalesce(c.name, m.channel_id),
			coalesce(
				nullif(mem.display_name, ''),
				nullif(mem.nick, ''),
				nullif(mem.global_name, ''),
				nullif(mem.username, ''),
				nullif(json_extract(m.raw_json, '$.author.global_name'), ''),
				nullif(json_extract(m.raw_json, '$.author.username'), ''),
				coalesce(m.author_id, '')
			),
			case when trim(coalesce(m.content, '')) <> '' then m.content else m.normalized_content end,
			(select coalesce(sum(json_extract(value, '$.count')), 0) from json_each(json_extract(m.raw_json, '$.reactions')))
		from messages m
		left join channels c on c.id = m.channel_id
		left join members mem on mem.guild_id = m.guild_id and mem.user_id = m.author_id
		` + where + `
			and json_extract(m.raw_json, '$.reactions') is not null
			and json_array_length(json_extract(m.raw_json, '$.reactions')) > 0
		order by 5 desc
		limit 10
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ReactedMessage
	for rows.Next() {
		var row ReactedMessage
		if err := rows.Scan(&row.MessageID, &row.ChannelName, &row.AuthorName, &row.Content, &row.ReactionCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func analyticsGuildFilter(alias string, guildIDs []string, args *[]any) string {
	if len(guildIDs) == 0 {
		return "where 1=1"
	}
	for _, id := range guildIDs {
		*args = append(*args, id)
	}
	ph := make([]string, len(guildIDs))
	for i := range ph {
		ph[i] = "?"
	}
	return "where " + alias + ".guild_id in (" + strings.Join(ph, ", ") + ")"
}
