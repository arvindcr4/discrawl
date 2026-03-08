package cli

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/steipete/discrawl/internal/store"
)

const defaultExportLimit = 10000

func (r *runtime) runExport(args []string) error {
	if len(args) == 0 {
		return usageErr(fmt.Errorf("export requires a format: csv, json, or markdown"))
	}
	switch args[0] {
	case "csv":
		return r.runExportCSV(args[1:])
	case "json":
		return r.runExportJSON(args[1:])
	case "markdown", "md":
		return r.runExportMarkdown(args[1:])
	default:
		return usageErr(fmt.Errorf("unknown export format %q (use csv, json, or markdown)", args[0]))
	}
}

func (r *runtime) parseExportFlags(name string, args []string) (store.MessageListOptions, string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	channel := fs.String("channel", "", "")
	author := fs.String("author", "", "")
	days := fs.Int("days", 0, "")
	since := fs.String("since", "", "")
	before := fs.String("before", "", "")
	limit := fs.Int("limit", defaultExportLimit, "")
	all := fs.Bool("all", false, "")
	includeEmpty := fs.Bool("include-empty", false, "")
	guildsFlag := fs.String("guilds", "", "")
	guildFlag := fs.String("guild", "", "")
	output := fs.String("output", "", "")
	fs.StringVar(output, "o", "", "")
	if err := fs.Parse(args); err != nil {
		return store.MessageListOptions{}, "", usageErr(err)
	}
	if fs.NArg() != 0 {
		return store.MessageListOptions{}, "", usageErr(fmt.Errorf("export %s takes flags only", name))
	}
	if *days < 0 {
		return store.MessageListOptions{}, "", usageErr(fmt.Errorf("--days must be >= 0"))
	}
	if *days > 0 && strings.TrimSpace(*since) != "" {
		return store.MessageListOptions{}, "", usageErr(fmt.Errorf("use either --days or --since"))
	}
	if *limit < 0 {
		return store.MessageListOptions{}, "", usageErr(fmt.Errorf("--limit must be >= 0"))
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
			return store.MessageListOptions{}, "", usageErr(fmt.Errorf("invalid --since: %w", err))
		}
	}
	if strings.TrimSpace(*before) != "" {
		beforeTime, err = time.Parse(time.RFC3339, *before)
		if err != nil {
			return store.MessageListOptions{}, "", usageErr(fmt.Errorf("invalid --before: %w", err))
		}
	}

	guildIDs := r.resolveSearchGuilds(*guildFlag, *guildsFlag)
	if strings.TrimSpace(*channel) == "" && strings.TrimSpace(*author) == "" && sinceTime.IsZero() && beforeTime.IsZero() && len(guildIDs) == 0 {
		return store.MessageListOptions{}, "", usageErr(fmt.Errorf("export needs at least one filter (--channel, --author, --since, --before, --days, --guild)"))
	}
	if *all {
		*limit = 0
	}

	opts := store.MessageListOptions{
		GuildIDs:     guildIDs,
		Channel:      *channel,
		Author:       *author,
		Since:        sinceTime,
		Before:       beforeTime,
		Limit:        *limit,
		IncludeEmpty: *includeEmpty,
	}
	return opts, *output, nil
}

func (r *runtime) runExportCSV(args []string) error {
	opts, outputPath, err := r.parseExportFlags("csv", args)
	if err != nil {
		return err
	}
	rows, err := r.store.ListMessages(r.ctx, opts)
	if err != nil {
		return err
	}
	w, closer, err := exportWriter(r.stdout, outputPath)
	if err != nil {
		return err
	}
	defer closer()
	return writeCSV(w, rows)
}

func (r *runtime) runExportJSON(args []string) error {
	opts, outputPath, err := r.parseExportFlags("json", args)
	if err != nil {
		return err
	}
	rows, err := r.store.ListMessages(r.ctx, opts)
	if err != nil {
		return err
	}
	w, closer, err := exportWriter(r.stdout, outputPath)
	if err != nil {
		return err
	}
	defer closer()
	return writeJSON(w, rows)
}

func (r *runtime) runExportMarkdown(args []string) error {
	opts, outputPath, err := r.parseExportFlags("markdown", args)
	if err != nil {
		return err
	}
	rows, err := r.store.ListMessages(r.ctx, opts)
	if err != nil {
		return err
	}
	w, closer, err := exportWriter(r.stdout, outputPath)
	if err != nil {
		return err
	}
	defer closer()
	return writeMarkdown(w, rows)
}

func exportWriter(stdout io.Writer, outputPath string) (io.Writer, func(), error) {
	if outputPath == "" {
		return stdout, func() {}, nil
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return nil, nil, fmt.Errorf("create output file: %w", err)
	}
	return f, func() { _ = f.Close() }, nil
}

func writeCSV(w io.Writer, rows []store.MessageRow) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()
	header := []string{"message_id", "guild_id", "channel_id", "channel_name", "author_id", "author_name", "content", "created_at", "reply_to_message_id", "has_attachments", "pinned"}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		record := []string{
			row.MessageID,
			row.GuildID,
			row.ChannelID,
			row.ChannelName,
			row.AuthorID,
			row.AuthorName,
			row.Content,
			formatTime(row.CreatedAt),
			row.ReplyToMessage,
			boolStr(row.HasAttachments),
			boolStr(row.Pinned),
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	return cw.Error()
}

func writeJSON(w io.Writer, rows []store.MessageRow) error {
	if rows == nil {
		rows = []store.MessageRow{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rows)
}

func writeMarkdown(w io.Writer, rows []store.MessageRow) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "_No messages found._")
		return err
	}

	grouped := groupByChannel(rows)
	channelNames := make([]string, 0, len(grouped))
	for name := range grouped {
		channelNames = append(channelNames, name)
	}
	sort.Strings(channelNames)

	for ci, channelName := range channelNames {
		msgs := grouped[channelName]
		if ci > 0 {
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
		displayName := channelName
		if displayName == "" {
			displayName = msgs[0].ChannelID
		}
		if _, err := fmt.Fprintf(w, "# #%s\n\n", displayName); err != nil {
			return err
		}

		for _, msg := range msgs {
			authorDisplay := msg.AuthorName
			if authorDisplay == "" {
				authorDisplay = msg.AuthorID
			}
			ts := formatTime(msg.CreatedAt)

			prefix := ""
			if msg.ReplyToMessage != "" {
				prefix = fmt.Sprintf(" (reply to %s)", msg.ReplyToMessage)
			}

			if _, err := fmt.Fprintf(w, "**%s** _%s_%s\n", authorDisplay, ts, prefix); err != nil {
				return err
			}

			content := strings.TrimSpace(msg.Content)
			if content == "" {
				content = "_[empty message]_"
			}
			if _, err := fmt.Fprintf(w, "%s\n\n", content); err != nil {
				return err
			}
		}
	}
	return nil
}

func groupByChannel(rows []store.MessageRow) map[string][]store.MessageRow {
	grouped := make(map[string][]store.MessageRow)
	for _, row := range rows {
		key := row.ChannelName
		grouped[key] = append(grouped[key], row)
	}
	return grouped
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
