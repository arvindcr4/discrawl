package sentiment

import (
	"testing"
	"github.com/stretchr/testify/require"
)

func TestAnalyzerScoreText(t *testing.T) {
	t.Parallel()
	a := NewAnalyzer()
	tests := []struct {
		name     string
		text     string
		wantSign int
	}{
		{"positive message", "this is great and amazing work", 1},
		{"negative message", "this is terrible and awful", -1},
		{"neutral message", "the meeting is at 3pm in room 42", 0},
		{"mixed leans positive", "good progress but some issues remain", 1},
		{"empty string", "", 0},
		{"only positive words", "love love love", 1},
		{"only negative words", "hate hate hate", -1},
		{"case insensitive", "GREAT Amazing AWESOME", 1},
		{"with punctuation", "this is great! amazing!! wow!!!", 1},
		{"discord lingo positive", "lol that's hilarious and fun", 1},
		{"discord lingo negative", "this sucks, so buggy and broken", -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			score := a.ScoreText(tt.text)
			switch tt.wantSign {
			case 1:
				require.Greater(t, float64(score), 0.0, "expected positive for %q, got %f", tt.text, score)
			case -1:
				require.Less(t, float64(score), 0.0, "expected negative for %q, got %f", tt.text, score)
			case 0:
				require.InDelta(t, 0.0, float64(score), 0.001, "expected neutral for %q, got %f", tt.text, score)
			}
		})
	}
}

func TestScoreBounds(t *testing.T) {
	t.Parallel()
	a := NewAnalyzer()
	score := a.ScoreText("great amazing awesome excellent fantastic wonderful love perfect brilliant outstanding")
	require.LessOrEqual(t, float64(score), 1.0)
	require.GreaterOrEqual(t, float64(score), -1.0)
	score = a.ScoreText("terrible awful horrible hate disgusting stupid broken failure useless boring")
	require.LessOrEqual(t, float64(score), 1.0)
	require.GreaterOrEqual(t, float64(score), -1.0)
}

func TestTokenize(t *testing.T) {
	t.Parallel()
	words := tokenize("Hello, World! It's great.")
	require.Equal(t, []string{"hello", "world", "it's", "great"}, words)
	words = tokenize("")
	require.Nil(t, words)
	words = tokenize("   ")
	require.Nil(t, words)
}

func TestNewAnalyzerHasWords(t *testing.T) {
	t.Parallel()
	a := NewAnalyzer()
	require.NotEmpty(t, a.positive)
	require.NotEmpty(t, a.negative)
}
