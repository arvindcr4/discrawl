package sentiment

import (
	"strings"
	"time"
)

// Score represents a sentiment score in the range [-1.0, 1.0].
type Score float64

// Message holds a message with its computed sentiment score.
type Message struct {
	MessageID   string    `json:"message_id"`
	GuildID     string    `json:"guild_id"`
	ChannelID   string    `json:"channel_id"`
	ChannelName string    `json:"channel_name"`
	AuthorID    string    `json:"author_id"`
	AuthorName  string    `json:"author_name"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at"`
	Score       Score     `json:"score"`
}

// ChannelSentiment holds average sentiment for a channel.
type ChannelSentiment struct {
	ChannelID    string `json:"channel_id"`
	ChannelName  string `json:"channel_name"`
	MessageCount int    `json:"message_count"`
	AvgScore     Score  `json:"avg_score"`
}

// TimeBucket holds sentiment for a time period.
type TimeBucket struct {
	Period       string `json:"period"`
	MessageCount int    `json:"message_count"`
	AvgScore     Score  `json:"avg_score"`
}

// Report contains the full sentiment analysis results.
type Report struct {
	TotalMessages    int                `json:"total_messages"`
	OverallAvg       Score              `json:"overall_avg"`
	ByChannel        []ChannelSentiment `json:"by_channel"`
	OverTime         []TimeBucket       `json:"over_time"`
	MostPositive     []Message          `json:"most_positive"`
	MostNegative     []Message          `json:"most_negative"`
	HighlightLimit   int                `json:"-"`
	TimeBucketFormat string             `json:"-"`
}

// Analyzer scores messages using keyword-based sentiment analysis.
type Analyzer struct {
	positive map[string]struct{}
	negative map[string]struct{}
}

// NewAnalyzer creates an Analyzer with default positive/negative word lists.
func NewAnalyzer() *Analyzer {
	return &Analyzer{
		positive: toSet(positiveWords),
		negative: toSet(negativeWords),
	}
}

// ScoreText computes a sentiment score for the given text.
func (a *Analyzer) ScoreText(text string) Score {
	words := tokenize(text)
	var pos, neg int
	for _, w := range words {
		if _, ok := a.positive[w]; ok {
			pos++
		}
		if _, ok := a.negative[w]; ok {
			neg++
		}
	}
	total := pos + neg
	if total == 0 {
		return 0
	}
	score := float64(pos-neg) / float64(total)
	if score > 1.0 {
		score = 1.0
	}
	if score < -1.0 {
		score = -1.0
	}
	return Score(score)
}

func tokenize(text string) []string {
	text = strings.ToLower(text)
	var words []string
	var current strings.Builder
	for _, r := range text {
		if (r >= 'a' && r <= 'z') || r == '\'' {
			current.WriteRune(r)
		} else {
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
		}
	}
	if current.Len() > 0 {
		words = append(words, current.String())
	}
	return words
}

func toSet(words []string) map[string]struct{} {
	s := make(map[string]struct{}, len(words))
	for _, w := range words {
		s[w] = struct{}{}
	}
	return s
}

var positiveWords = []string{
	"good", "great", "awesome", "amazing", "excellent",
	"fantastic", "wonderful", "love", "loved", "loving",
	"like", "liked", "enjoy", "enjoyed", "enjoying",
	"happy", "glad", "pleased", "thankful", "grateful",
	"thanks", "thank", "appreciate", "appreciated",
	"beautiful", "brilliant", "perfect", "outstanding",
	"impressive", "incredible", "superb", "magnificent",
	"helpful", "useful", "nice", "cool", "sweet",
	"best", "better", "exciting", "excited",
	"fun", "funny", "hilarious", "lol", "lmao",
	"agree", "agreed", "yes", "yep", "yeah",
	"absolutely", "definitely", "certainly",
	"welcome", "congrats", "congratulations",
	"bravo", "cheers", "hooray", "yay",
	"solved", "fixed", "works", "working",
	"success", "successful", "win", "won",
	"recommend", "recommended", "reliable",
	"easy", "simple", "clean", "elegant",
	"fast", "quick", "efficient", "smooth",
	"strong", "powerful", "robust",
	"interested", "interesting", "fascinating",
	"creative", "innovative", "genius",
	"progress", "improve", "improved", "improvement",
	"positive", "optimistic", "hopeful",
}

var negativeWords = []string{
	"bad", "terrible", "awful", "horrible", "worst",
	"hate", "hated", "hating", "dislike", "disliked",
	"angry", "furious", "annoyed", "annoying", "irritating",
	"frustrated", "frustrating", "disappointment", "disappointed", "disappointing",
	"sad", "unhappy", "miserable", "depressed", "depressing",
	"ugly", "disgusting", "nasty", "gross", "yuck",
	"stupid", "dumb", "idiotic", "foolish", "ridiculous",
	"fail", "failed", "failure", "failing",
	"broken", "bug", "bugs", "buggy", "crash", "crashed", "crashing",
	"error", "errors", "wrong", "incorrect",
	"slow", "laggy", "lag", "latency",
	"useless", "pointless", "waste", "wasted",
	"problem", "problems", "issue", "issues",
	"sucks", "suck", "sucked",
	"boring", "bored", "tedious",
	"confusing", "confused", "confusion",
	"difficult", "hard", "complicated", "complex",
	"worse", "worst", "poorly",
	"never", "nobody", "nothing",
	"impossible", "hopeless", "helpless",
	"toxic", "spam", "scam",
	"disagree", "no", "nope", "nah",
	"unfortunately", "sorry",
	"pain", "painful", "suffer", "suffering",
	"fear", "afraid", "scared", "worry", "worried",
	"reject", "rejected", "deny", "denied",
	"remove", "removed", "delete", "deleted",
	"block", "blocked", "ban", "banned",
	"complaint", "complain", "complained",
	"negative", "pessimistic",
}
