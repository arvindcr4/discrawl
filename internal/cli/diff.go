package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/steipete/discrawl/internal/store"
)

func (r *runtime) runDiff(args []string) error {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	since := fs.String("since", "", "")
	days := fs.Int("days", 0, "")
	guildsFlag := fs.String("guilds", "", "")
	guildFlag := fs.String("guild", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 0 {
		return usageErr(fmt.Errorf("diff takes flags only"))
	}
	if *days < 0 {
		return usageErr(fmt.Errorf("--days must be >= 0"))
	}
	if *days > 0 && strings.TrimSpace(*since) != "" {
		return usageErr(fmt.Errorf("use either --days or --since"))
	}

	var sinceTime time.Time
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
	if sinceTime.IsZero() {
		lastSync, syncErr := r.store.LastSyncTime(r.ctx)
		if syncErr != nil {
			return syncErr
		}
		if lastSync.IsZero() {
			return usageErr(fmt.Errorf("no previous sync found; use --since or --days"))
		}
		sinceTime = lastSync
	}

	guildIDs := r.resolveSearchGuilds(*guildFlag, *guildsFlag)
	result, diffErr := r.store.Diff(r.ctx, store.DiffOptions{
		Since:    sinceTime,
		GuildIDs: guildIDs,
	})
	if diffErr != nil {
		return diffErr
	}
	return r.printDiff(result)
}

func (r *runtime) printDiff(result store.DiffResult) error {
	if r.json {
		return r.print(result)
	}
	return printDiffHuman(r.stdout, result)
}

func printDiffHuman(w io.Writer, d store.DiffResult) error {
	_, _ = fmt.Fprintf(w, "since=%s\n", diffFormatTime(d.Since))
	_, _ = fmt.Fprintf(w, "new_messages=%d\n", d.NewMessages)
	_, _ = fmt.Fprintf(w, "deleted_messages=%d\n", d.DeletedMessages)
	_, _ = fmt.Fprintf(w, "edited_messages=%d\n", d.EditedMessages)
	_, _ = fmt.Fprintf(w, "new_members=%d\n", d.NewMembers)
	_, _ = fmt.Fprintf(w, "new_channels=%d\n", d.NewChannels)
	_, _ = fmt.Fprintf(w, "new_threads=%d\n", d.NewThreads)

	if len(d.TopChannels) > 0 {
		_, _ = fmt.Fprintln(w, "\ntop channels:")
		for _, ch := range d.TopChannels {
			name := ch.ChannelName
			if name == "" {
				name = ch.ChannelID
			}
			_, _ = fmt.Fprintf(w, "  %s  %d messages\n", name, ch.Count)
		}
	}

	if len(d.TopAuthors) > 0 {
		_, _ = fmt.Fprintln(w, "\ntop authors:")
		for _, a := range d.TopAuthors {
			name := a.AuthorName
			if name == "" {
				name = a.AuthorID
			}
			_, _ = fmt.Fprintf(w, "  %s  %d messages\n", name, a.Count)
		}
	}

	if len(d.DeletedIDs) > 0 {
		_, _ = fmt.Fprintf(w, "\ndeleted message ids: %s\n", strings.Join(d.DeletedIDs, ", "))
	}

	if len(d.JoinedMembers) > 0 {
		_, _ = fmt.Fprintln(w, "\nnew members:")
		for _, m := range d.JoinedMembers {
			name := firstNonEmpty(m.DisplayName, m.Nick, m.GlobalName, m.Username)
			_, _ = fmt.Fprintf(w, "  %s (%s)\n", name, m.UserID)
		}
	}

	if len(d.CreatedChannels) > 0 {
		_, _ = fmt.Fprintln(w, "\nnew channels:")
		for _, ch := range d.CreatedChannels {
			_, _ = fmt.Fprintf(w, "  %s [%s] (%s)\n", ch.Name, ch.Kind, ch.ID)
		}
	}

	if len(d.RecentMessages) > 0 {
		_, _ = fmt.Fprintln(w, "\nrecent messages:")
		for _, msg := range d.RecentMessages {
			content := msg.Content
			if len(content) > 120 {
				content = content[:120] + "..."
			}
			_, _ = fmt.Fprintf(w, "  [%s] %s: %s\n", msg.ChannelName, msg.AuthorName, content)
		}
	}

	return nil
}

func diffFormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
