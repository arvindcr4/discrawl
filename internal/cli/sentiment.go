package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/steipete/discrawl/internal/sentiment"
	"github.com/steipete/discrawl/internal/store"
)

const (
	defaultSentimentLimit     = 10000
	defaultSentimentHighlight = 5
)

func (r *runtime) runSentiment(args []string) error {
	fs := flag.NewFlagSet("sentiment", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	channel := fs.String("channel", "", "")
	author := fs.String("author", "", "")
	days := fs.Int("days", 0, "")
	since := fs.String("since", "", "")
	before := fs.String("before", "", "")
	limit := fs.Int("limit", defaultSentimentLimit, "")
	top := fs.Int("top", defaultSentimentHighlight, "")
	guildsFlag := fs.String("guilds", "", "")
	guildFlag := fs.String("guild", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 0 {
		return usageErr(fmt.Errorf("sentiment takes flags only"))
	}
	if *days < 0 {
		return usageErr(fmt.Errorf("--days must be >= 0"))
	}
	if *days > 0 && strings.TrimSpace(*since) != "" {
		return usageErr(fmt.Errorf("use either --days or --since"))
	}
	if *limit < 0 {
		return usageErr(fmt.Errorf("--limit must be >= 0"))
	}
	if *top < 1 {
		return usageErr(fmt.Errorf("--top must be >= 1"))
	}

	var sinceTime time.Time
	var beforeTime time.Time
	var err error
	if *days > 0 {
		now := time.Now().UTC()
		if r.now != nil {
			now = r.now().UTC()
		}
		sinceTime = now.Add(-time.Duration(*days) * 24 * time.Hour)
	}
	if strings.TrimSpace(*since) != "" {
		sinceTime, err = time.Parse(time.RFC3339, *since)
		if err != nil {
			return usageErr(fmt.Errorf("invalid --since: %w", err))
		}
	}
	if strings.TrimSpace(*before) != "" {
		beforeTime, err = time.Parse(time.RFC3339, *before)
		if err != nil {
			return usageErr(fmt.Errorf("invalid --before: %w", err))
		}
	}

	guildIDs := r.resolveSearchGuilds(*guildFlag, *guildsFlag)
	if strings.TrimSpace(*channel) == "" &&
		strings.TrimSpace(*author) == "" &&
		sinceTime.IsZero() &&
		beforeTime.IsZero() &&
		len(guildIDs) == 0 {
		return usageErr(fmt.Errorf("sentiment needs at least one filter (--channel, --author, --days, --since, --before, --guild, --guilds)"))
	}

	messages, err := r.store.ListMessages(r.ctx, store.MessageListOptions{
		GuildIDs: guildIDs,
		Channel:  *channel,
		Author:   *author,
		Since:    sinceTime,
		Before:   beforeTime,
		Limit:    *limit,
	})
	if err != nil {
		return err
	}

	analyzer := sentiment.NewAnalyzer()
	scored := make([]sentiment.Message, 0, len(messages))
	for _, m := range messages {
		score := analyzer.ScoreText(m.Content)
		scored = append(scored, sentiment.Message{
			MessageID:   m.MessageID,
			GuildID:     m.GuildID,
			ChannelID:   m.ChannelID,
			ChannelName: m.ChannelName,
			AuthorID:    m.AuthorID,
			AuthorName:  m.AuthorName,
			Content:     m.Content,
			CreatedAt:   m.CreatedAt,
			Score:       score,
		})
	}

	report := sentiment.BuildReport(scored, *top, "2006-01-02")

	if r.json {
		return r.print(report)
	}
	return printSentimentReport(r.stdout, report)
}

func printSentimentReport(w io.Writer, report sentiment.Report) error {
	_, _ = fmt.Fprintf(w, "Sentiment Analysis (%d messages, overall avg: %+.3f)\n", report.TotalMessages, report.OverallAvg)

	if len(report.ByChannel) > 0 {
		_, _ = fmt.Fprintf(w, "\n--- Average Sentiment by Channel ---\n")
		tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "CHANNEL\tMESSAGES\tAVG SCORE")
		for _, ch := range report.ByChannel {
			name := ch.ChannelName
			if name == "" {
				name = ch.ChannelID
			}
			_, _ = fmt.Fprintf(tw, "%s\t%d\t%+.3f\n", name, ch.MessageCount, ch.AvgScore)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	if len(report.OverTime) > 0 {
		_, _ = fmt.Fprintf(w, "\n--- Sentiment Trend Over Time ---\n")
		tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "PERIOD\tMESSAGES\tAVG SCORE")
		for _, tb := range report.OverTime {
			_, _ = fmt.Fprintf(tw, "%s\t%d\t%+.3f\n", tb.Period, tb.MessageCount, tb.AvgScore)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	if len(report.MostPositive) > 0 {
		_, _ = fmt.Fprintf(w, "\n--- Most Positive Messages ---\n")
		tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "SCORE\tCHANNEL\tAUTHOR\tDATE\tCONTENT")
		for _, m := range report.MostPositive {
			content := sentimentTruncate(m.Content, 80)
			_, _ = fmt.Fprintf(tw, "%+.3f\t%s\t%s\t%s\t%s\n", m.Score, sentimentChannelLabel(m), sentimentAuthorLabel(m), formatTime(m.CreatedAt), content)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	if len(report.MostNegative) > 0 {
		_, _ = fmt.Fprintf(w, "\n--- Most Negative Messages ---\n")
		tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "SCORE\tCHANNEL\tAUTHOR\tDATE\tCONTENT")
		for _, m := range report.MostNegative {
			content := sentimentTruncate(m.Content, 80)
			_, _ = fmt.Fprintf(tw, "%+.3f\t%s\t%s\t%s\t%s\n", m.Score, sentimentChannelLabel(m), sentimentAuthorLabel(m), formatTime(m.CreatedAt), content)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	return nil
}

func sentimentChannelLabel(m sentiment.Message) string {
	if m.ChannelName != "" {
		return m.ChannelName
	}
	return m.ChannelID
}

func sentimentAuthorLabel(m sentiment.Message) string {
	if m.AuthorName != "" {
		return m.AuthorName
	}
	return m.AuthorID
}

func sentimentTruncate(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
