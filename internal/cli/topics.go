package cli

import (
	"flag"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/steipete/discrawl/internal/store"
)

const (
	defaultTopicLimit = 20
	minWordLength     = 3
)

type topicResult struct {
	Word        string `json:"word"`
	Count       int    `json:"count"`
	ChannelName string `json:"channel_name,omitempty"`
	Period      string `json:"period,omitempty"`
}

func (r *runtime) runTopics(args []string) error {
	fs := flag.NewFlagSet("topics", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	channel := fs.String("channel", "", "")
	days := fs.Int("days", 0, "")
	since := fs.String("since", "", "")
	before := fs.String("before", "", "")
	limit := fs.Int("limit", defaultTopicLimit, "")
	period := fs.String("period", "", "")
	byChannel := fs.Bool("by-channel", false, "")
	guildsFlag := fs.String("guilds", "", "")
	guildFlag := fs.String("guild", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 0 {
		return usageErr(fmt.Errorf("topics takes flags only"))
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
	periodValue := strings.TrimSpace(strings.ToLower(*period))
	if periodValue != "" && periodValue != "day" && periodValue != "week" && periodValue != "month" {
		return usageErr(fmt.Errorf("--period must be day, week, or month"))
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
	if strings.TrimSpace(*channel) == "" && sinceTime.IsZero() && beforeTime.IsZero() && len(guildIDs) == 0 {
		return usageErr(fmt.Errorf("topics needs at least one filter (--days, --since, --before, --channel, --guild)"))
	}
	messages, err := r.store.ListTopicMessages(r.ctx, store.TopicOptions{
		GuildIDs: guildIDs,
		Channel:  *channel,
		Since:    sinceTime,
		Before:   beforeTime,
	})
	if err != nil {
		return err
	}
	topicLimit := *limit
	if topicLimit == 0 {
		topicLimit = defaultTopicLimit
	}
	var results []topicResult
	switch {
	case *byChannel:
		results = extractTopicsByChannel(messages, topicLimit)
	case periodValue != "":
		results = extractTopicsByPeriod(messages, periodValue, topicLimit)
	default:
		results = extractTopics(messages, topicLimit)
	}
	return r.print(results)
}

func extractTopics(messages []store.TopicMessage, limit int) []topicResult {
	counts := make(map[string]int)
	for _, msg := range messages {
		for _, word := range tokenize(msg.Content) {
			counts[word]++
		}
	}
	return topResultsFromCounts(counts, limit, "", "")
}

func extractTopicsByChannel(messages []store.TopicMessage, limit int) []topicResult {
	channelCounts := make(map[string]map[string]int)
	for _, msg := range messages {
		ch := msg.ChannelName
		if ch == "" {
			ch = "(unknown)"
		}
		if channelCounts[ch] == nil {
			channelCounts[ch] = make(map[string]int)
		}
		for _, word := range tokenize(msg.Content) {
			channelCounts[ch][word]++
		}
	}
	channels := make([]string, 0, len(channelCounts))
	for ch := range channelCounts {
		channels = append(channels, ch)
	}
	sort.Strings(channels)
	var results []topicResult
	for _, ch := range channels {
		results = append(results, topResultsFromCounts(channelCounts[ch], limit, ch, "")...)
	}
	return results
}

func extractTopicsByPeriod(messages []store.TopicMessage, period string, limit int) []topicResult {
	periodCounts := make(map[string]map[string]int)
	for _, msg := range messages {
		key := periodKey(msg.CreatedAt, period)
		if periodCounts[key] == nil {
			periodCounts[key] = make(map[string]int)
		}
		for _, word := range tokenize(msg.Content) {
			periodCounts[key][word]++
		}
	}
	periods := make([]string, 0, len(periodCounts))
	for p := range periodCounts {
		periods = append(periods, p)
	}
	sort.Strings(periods)
	var results []topicResult
	for _, p := range periods {
		results = append(results, topResultsFromCounts(periodCounts[p], limit, "", p)...)
	}
	return results
}

func periodKey(t time.Time, period string) string {
	switch period {
	case "day":
		return t.UTC().Format("2006-01-02")
	case "week":
		year, week := t.UTC().ISOWeek()
		return fmt.Sprintf("%d-W%02d", year, week)
	case "month":
		return t.UTC().Format("2006-01")
	default:
		return t.UTC().Format("2006-01-02")
	}
}

func topResultsFromCounts(counts map[string]int, limit int, channel, period string) []topicResult {
	type wc struct{ word string; count int }
	ranked := make([]wc, 0, len(counts))
	for word, count := range counts {
		ranked = append(ranked, wc{word, count})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count != ranked[j].count {
			return ranked[i].count > ranked[j].count
		}
		return ranked[i].word < ranked[j].word
	})
	if limit > 0 && len(ranked) > limit {
		ranked = ranked[:limit]
	}
	results := make([]topicResult, len(ranked))
	for i, w := range ranked {
		results[i] = topicResult{Word: w.word, Count: w.count, ChannelName: channel, Period: period}
	}
	return results
}

var urlPattern = regexp.MustCompile(`https?://\S+`)

func tokenize(text string) []string {
	text = urlPattern.ReplaceAllString(text, "")
	var words []string
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(word) < minWordLength || isStopWord(word) {
			continue
		}
		words = append(words, word)
	}
	return words
}

func printTopics(w io.Writer, results []topicResult) error {
	if len(results) == 0 {
		_, err := fmt.Fprintln(w, "No topics found.")
		return err
	}
	hasPeriod, hasChannel := false, false
	for _, r := range results {
		if r.Period != "" { hasPeriod = true }
		if r.ChannelName != "" { hasChannel = true }
	}
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	var header []string
	if hasPeriod { header = append(header, "PERIOD") }
	if hasChannel { header = append(header, "CHANNEL") }
	header = append(header, "WORD", "COUNT")
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, r := range results {
		var cols []string
		if hasPeriod { cols = append(cols, r.Period) }
		if hasChannel { cols = append(cols, r.ChannelName) }
		cols = append(cols, r.Word, fmt.Sprintf("%d", r.Count))
		_, _ = fmt.Fprintln(tw, strings.Join(cols, "\t"))
	}
	return tw.Flush()
}

func printTopicsPlain(w io.Writer, results []topicResult) {
	for _, r := range results {
		_, _ = fmt.Fprintf(w, "%s\t%d\t%s\t%s\n", r.Word, r.Count, r.ChannelName, r.Period)
	}
}

func isStopWord(word string) bool {
	_, found := stopWords[word]
	return found
}

var stopWords = map[string]struct{}{
	"the": {}, "and": {}, "that": {}, "this": {}, "with": {},
	"for": {}, "are": {}, "but": {}, "not": {}, "you": {},
	"all": {}, "can": {}, "had": {}, "her": {}, "was": {},
	"one": {}, "our": {}, "out": {}, "has": {}, "have": {},
	"from": {}, "they": {}, "been": {}, "said": {}, "each": {},
	"which": {}, "their": {}, "will": {}, "other": {}, "about": {},
	"many": {}, "then": {}, "them": {}, "these": {}, "some": {},
	"would": {}, "make": {}, "like": {}, "into": {}, "time": {},
	"very": {}, "when": {}, "what": {}, "your": {}, "how": {},
	"were": {}, "more": {}, "way": {}, "could": {}, "its": {},
	"than": {}, "now": {}, "did": {}, "get": {}, "him": {},
	"just": {}, "know": {}, "also": {}, "here": {}, "after": {},
	"should": {}, "well": {}, "any": {}, "only": {}, "new": {},
	"those": {}, "much": {}, "being": {}, "over": {}, "such": {},
	"where": {}, "most": {}, "does": {}, "think": {}, "still": {},
	"back": {}, "through": {}, "before": {}, "too": {}, "going": {},
	"really": {}, "don": {}, "there": {}, "because": {}, "thing": {},
	"things": {}, "see": {}, "yeah": {}, "yes": {}, "got": {},
	"right": {}, "come": {}, "good": {}, "want": {}, "let": {},
	"say": {}, "she": {}, "his": {}, "use": {}, "even": {},
	"need": {}, "who": {}, "why": {}, "something": {}, "people": {},
	"actually": {}, "pretty": {}, "try": {}, "maybe": {}, "gonna": {},
	"sure": {}, "guess": {}, "lol": {}, "lmao": {}, "idk": {},
}
