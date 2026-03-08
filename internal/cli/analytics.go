package cli

import (
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/steipete/discrawl/internal/store"
)

func (r *runtime) runAnalytics(args []string) error {
	fs := flag.NewFlagSet("analytics", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	guild := fs.String("guild", "", "")
	guilds := fs.String("guilds", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() > 0 {
		return usageErr(fmt.Errorf("unexpected arguments: %v", fs.Args()))
	}
	guildIDs := r.resolveSearchGuilds(*guild, *guilds)
	result, err := r.store.Analytics(r.ctx, store.AnalyticsOptions{GuildIDs: guildIDs})
	if err != nil {
		return err
	}
	return r.print(result)
}

func printAnalyticsHuman(w io.Writer, a store.Analytics) error {
	_, _ = fmt.Fprintln(w, "=== Top Active Users ===")
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "RANK\tUSER\tMESSAGES")
	for i, u := range a.TopUsers {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%d\n", i+1, u.AuthorName, u.MessageCount)
	}
	_ = tw.Flush()

	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "=== Channel Activity ===")
	tw = tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "CHANNEL\tMESSAGES")
	for _, c := range a.ChannelActivity {
		_, _ = fmt.Fprintf(tw, "%s\t%d\n", c.ChannelName, c.MessageCount)
	}
	_ = tw.Flush()

	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "=== Hourly Activity ===")
	tw = tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "HOUR\tMESSAGES")
	for _, h := range a.HourlyActivity {
		_, _ = fmt.Fprintf(tw, "%02d:00\t%d\n", h.Hour, h.MessageCount)
	}
	_ = tw.Flush()

	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "=== Daily Activity ===")
	tw = tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "DAY\tMESSAGES")
	for _, d := range a.DailyActivity {
		_, _ = fmt.Fprintf(tw, "%s\t%d\n", d.DayName, d.MessageCount)
	}
	_ = tw.Flush()

	if len(a.TopReacted) > 0 {
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "=== Most Reacted Messages ===")
		tw = tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "REACTIONS\tCHANNEL\tAUTHOR\tCONTENT")
		for _, m := range a.TopReacted {
			content := m.Content
			if len(content) > 80 {
				content = content[:77] + "..."
			}
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", m.ReactionCount, m.ChannelName, m.AuthorName, content)
		}
		_ = tw.Flush()
	}

	return nil
}
