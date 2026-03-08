package store

import (
	"context"
	"time"
)

// DashboardData holds all data needed to render an HTML dashboard.
type DashboardData struct {
	GeneratedAt     time.Time            `json:"generated_at"`
	TotalMessages   int                  `json:"total_messages"`
	TotalMembers    int                  `json:"total_members"`
	TotalChannels   int                  `json:"total_channels"`
	MessagesByDate  []DateCount          `json:"messages_by_date"`
	TopContributors []ContributorRow     `json:"top_contributors"`
	ChannelActivity []ChannelActivityRow `json:"channel_activity"`
	RecentMessages  []RecentMessageRow   `json:"recent_messages"`
}

// DateCount represents a message count for a single date.
type DateCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// ContributorRow represents a top contributor with message count.
type ContributorRow struct {
	AuthorID     string `json:"author_id"`
	AuthorName   string `json:"author_name"`
	MessageCount int    `json:"message_count"`
}

// ChannelActivityRow represents message activity within a channel.
type ChannelActivityRow struct {
	ChannelID    string `json:"channel_id"`
	ChannelName  string `json:"channel_name"`
	MessageCount int    `json:"message_count"`
}

// RecentMessageRow represents a recent message for the dashboard feed.
type RecentMessageRow struct {
	MessageID   string    `json:"message_id"`
	ChannelName string    `json:"channel_name"`
	AuthorName  string    `json:"author_name"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at"`
}

// DashboardQuery fetches all data required to render an HTML dashboard.
func (s *Store) DashboardQuery(ctx context.Context) (DashboardData, error) {
	data := DashboardData{GeneratedAt: time.Now().UTC()}

	// Total counts.
	counts := map[string]*int{
		`select count(*) from messages`: &data.TotalMessages,
		`select count(*) from members`:  &data.TotalMembers,
		`select count(*) from channels`: &data.TotalChannels,
	}
	for query, target := range counts {
		if err := s.db.QueryRowContext(ctx, query).Scan(target); err != nil {
			return DashboardData{}, err
		}
	}

	// Messages per day (last 90 days).
	dateRows, err := s.db.QueryContext(ctx, `
		select date(created_at) as day, count(*) as cnt
		from messages
		where created_at >= date('now', '-90 days')
		group by day
		order by day asc
	`)
	if err != nil {
		return DashboardData{}, err
	}
	defer func() { _ = dateRows.Close() }()
	for dateRows.Next() {
		var row DateCount
		if err := dateRows.Scan(&row.Date, &row.Count); err != nil {
			return DashboardData{}, err
		}
		data.MessagesByDate = append(data.MessagesByDate, row)
	}
	if err := dateRows.Err(); err != nil {
		return DashboardData{}, err
	}

	// Top 25 contributors by message count.
	contribRows, err := s.db.QueryContext(ctx, `
		select
			coalesce(m.author_id, '') as author_id,
			coalesce(
				nullif(mem.display_name, ''),
				nullif(mem.nick, ''),
				nullif(mem.global_name, ''),
				nullif(mem.username, ''),
				nullif(json_extract(m.raw_json, '$.author.global_name'), ''),
				nullif(json_extract(m.raw_json, '$.author.username'), ''),
				m.author_id,
				'unknown'
			) as author_name,
			count(*) as cnt
		from messages m
		left join members mem on mem.guild_id = m.guild_id and mem.user_id = m.author_id
		where m.author_id is not null
		group by m.author_id
		order by cnt desc
		limit 25
	`)
	if err != nil {
		return DashboardData{}, err
	}
	defer func() { _ = contribRows.Close() }()
	for contribRows.Next() {
		var row ContributorRow
		if err := contribRows.Scan(&row.AuthorID, &row.AuthorName, &row.MessageCount); err != nil {
			return DashboardData{}, err
		}
		data.TopContributors = append(data.TopContributors, row)
	}
	if err := contribRows.Err(); err != nil {
		return DashboardData{}, err
	}

	// Channel activity breakdown.
	channelRows, err := s.db.QueryContext(ctx, `
		select
			m.channel_id,
			coalesce(c.name, m.channel_id) as channel_name,
			count(*) as cnt
		from messages m
		left join channels c on c.id = m.channel_id
		group by m.channel_id
		order by cnt desc
		limit 30
	`)
	if err != nil {
		return DashboardData{}, err
	}
	defer func() { _ = channelRows.Close() }()
	for channelRows.Next() {
		var row ChannelActivityRow
		if err := channelRows.Scan(&row.ChannelID, &row.ChannelName, &row.MessageCount); err != nil {
			return DashboardData{}, err
		}
		data.ChannelActivity = append(data.ChannelActivity, row)
	}
	if err := channelRows.Err(); err != nil {
		return DashboardData{}, err
	}

	// Recent 50 messages.
	recentRows, err := s.db.QueryContext(ctx, `
		select
			m.id,
			coalesce(c.name, m.channel_id) as channel_name,
			coalesce(
				nullif(mem.display_name, ''),
				nullif(mem.nick, ''),
				nullif(mem.global_name, ''),
				nullif(mem.username, ''),
				nullif(json_extract(m.raw_json, '$.author.global_name'), ''),
				nullif(json_extract(m.raw_json, '$.author.username'), ''),
				'unknown'
			) as author_name,
			case
				when trim(coalesce(m.content, '')) <> '' then m.content
				else m.normalized_content
			end as content,
			m.created_at
		from messages m
		left join channels c on c.id = m.channel_id
		left join members mem on mem.guild_id = m.guild_id and mem.user_id = m.author_id
		where trim(coalesce(m.normalized_content, '')) <> ''
		order by m.created_at desc
		limit 50
	`)
	if err != nil {
		return DashboardData{}, err
	}
	defer func() { _ = recentRows.Close() }()
	for recentRows.Next() {
		var row RecentMessageRow
		var created string
		if err := recentRows.Scan(&row.MessageID, &row.ChannelName, &row.AuthorName, &row.Content, &created); err != nil {
			return DashboardData{}, err
		}
		row.CreatedAt = parseTime(created)
		data.RecentMessages = append(data.RecentMessages, row)
	}
	if err := recentRows.Err(); err != nil {
		return DashboardData{}, err
	}

	return data, nil
}
