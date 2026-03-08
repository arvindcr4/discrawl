package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"strings"
	"time"

	"github.com/steipete/discrawl/internal/store"
)

func (r *runtime) runDashboard(args []string) error {
	fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	output := fs.String("output", "dashboard.html", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 0 {
		return usageErr(fmt.Errorf("dashboard takes flags only"))
	}

	data, err := r.store.DashboardQuery(r.ctx)
	if err != nil {
		return err
	}

	htmlContent, err := renderDashboardHTML(data)
	if err != nil {
		return fmt.Errorf("render dashboard: %w", err)
	}

	if err := os.WriteFile(*output, []byte(htmlContent), 0o644); err != nil {
		return fmt.Errorf("write dashboard: %w", err)
	}

	_, _ = fmt.Fprintf(r.stdout, "dashboard written to %s\n", *output)
	return nil
}

func renderDashboardHTML(data store.DashboardData) (string, error) {
	dateLabels, err := json.Marshal(extractDateLabels(data.MessagesByDate))
	if err != nil {
		return "", err
	}
	dateCounts, err := json.Marshal(extractDateCounts(data.MessagesByDate))
	if err != nil {
		return "", err
	}
	channelLabels, err := json.Marshal(extractChannelLabels(data.ChannelActivity))
	if err != nil {
		return "", err
	}
	channelCounts, err := json.Marshal(extractChannelCounts(data.ChannelActivity))
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Discrawl Dashboard</title>
<script src="https://cdn.jsdelivr.net/npm/chart.js@4.4.7/dist/chart.umd.min.js"></script>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;background:#1a1a2e;color:#e0e0e0;line-height:1.6}
.container{max-width:1200px;margin:0 auto;padding:24px}
h1{font-size:1.8rem;margin-bottom:8px;color:#e94560}
.subtitle{color:#888;margin-bottom:24px;font-size:0.9rem}
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:16px;margin-bottom:32px}
.stat-card{background:#16213e;border-radius:8px;padding:20px;text-align:center}
.stat-card .value{font-size:2rem;font-weight:700;color:#e94560}
.stat-card .label{font-size:0.85rem;color:#888;margin-top:4px}
.section{background:#16213e;border-radius:8px;padding:24px;margin-bottom:24px}
.section h2{font-size:1.2rem;margin-bottom:16px;color:#e94560}
canvas{width:100%!important;max-height:350px}
table{width:100%;border-collapse:collapse}
table th,table td{padding:10px 12px;text-align:left;border-bottom:1px solid #1a1a2e}
table th{color:#888;font-size:0.8rem;text-transform:uppercase;letter-spacing:0.5px}
table tr:hover{background:#1a1a2e}
.rank{color:#e94560;font-weight:700;min-width:32px;display:inline-block}
.msg-feed{list-style:none}
.msg-feed li{padding:12px 0;border-bottom:1px solid #1a1a2e}
.msg-feed li:last-child{border-bottom:none}
.msg-meta{font-size:0.8rem;color:#888;margin-bottom:4px}
.msg-meta .channel{color:#e94560}
.msg-meta .author{color:#0f3460;font-weight:600}
.msg-content{font-size:0.95rem;word-break:break-word}
.grid-2{display:grid;grid-template-columns:1fr 1fr;gap:24px}
@media(max-width:768px){.grid-2{grid-template-columns:1fr}}
</style>
</head>
<body>
<div class="container">
<h1>Discrawl Dashboard</h1>
<p class="subtitle">Generated `)
	b.WriteString(html.EscapeString(data.GeneratedAt.Format(time.RFC3339)))
	b.WriteString(`</p>

<div class="stats">
<div class="stat-card"><div class="value">`)
	b.WriteString(fmt.Sprintf("%d", data.TotalMessages))
	b.WriteString(`</div><div class="label">Messages</div></div>
<div class="stat-card"><div class="value">`)
	b.WriteString(fmt.Sprintf("%d", data.TotalMembers))
	b.WriteString(`</div><div class="label">Members</div></div>
<div class="stat-card"><div class="value">`)
	b.WriteString(fmt.Sprintf("%d", data.TotalChannels))
	b.WriteString(`</div><div class="label">Channels</div></div>
</div>

<div class="section">
<h2>Message Count Over Time</h2>
<canvas id="timeChart"></canvas>
</div>

<div class="grid-2">
<div class="section">
<h2>Top Contributors</h2>
<table>
<thead><tr><th>#</th><th>Name</th><th>Messages</th></tr></thead>
<tbody>
`)
	for i, c := range data.TopContributors {
		b.WriteString("<tr><td><span class=\"rank\">")
		b.WriteString(fmt.Sprintf("%d", i+1))
		b.WriteString("</span></td><td>")
		b.WriteString(html.EscapeString(c.AuthorName))
		b.WriteString("</td><td>")
		b.WriteString(fmt.Sprintf("%d", c.MessageCount))
		b.WriteString("</td></tr>\n")
	}
	b.WriteString(`</tbody>
</table>
</div>

<div class="section">
<h2>Channel Activity</h2>
<canvas id="channelChart"></canvas>
</div>
</div>

<div class="section">
<h2>Recent Messages</h2>
<ul class="msg-feed">
`)
	for _, m := range data.RecentMessages {
		b.WriteString(`<li><div class="msg-meta"><span class="channel">#`)
		b.WriteString(html.EscapeString(m.ChannelName))
		b.WriteString(`</span> &middot; <span class="author">`)
		b.WriteString(html.EscapeString(m.AuthorName))
		b.WriteString(`</span> &middot; `)
		b.WriteString(html.EscapeString(m.CreatedAt.Format(time.RFC3339)))
		b.WriteString(`</div><div class="msg-content">`)
		b.WriteString(html.EscapeString(dashTruncate(m.Content, 300)))
		b.WriteString("</div></li>\n")
	}
	b.WriteString(`</ul>
</div>

</div>
<script>
const timeCtx = document.getElementById('timeChart').getContext('2d');
new Chart(timeCtx, {
  type: 'line',
  data: {
    labels: `)
	b.Write(dateLabels)
	b.WriteString(`,
    datasets: [{
      label: 'Messages',
      data: `)
	b.Write(dateCounts)
	b.WriteString(`,
      borderColor: '#e94560',
      backgroundColor: 'rgba(233,69,96,0.15)',
      fill: true,
      tension: 0.3,
      pointRadius: 2
    }]
  },
  options: {
    responsive: true,
    plugins: { legend: { display: false } },
    scales: {
      x: { ticks: { color: '#888', maxTicksLimit: 15 }, grid: { color: '#1a1a2e' } },
      y: { ticks: { color: '#888' }, grid: { color: '#1a1a2e' }, beginAtZero: true }
    }
  }
});

const chCtx = document.getElementById('channelChart').getContext('2d');
new Chart(chCtx, {
  type: 'bar',
  data: {
    labels: `)
	b.Write(channelLabels)
	b.WriteString(`,
    datasets: [{
      label: 'Messages',
      data: `)
	b.Write(channelCounts)
	b.WriteString(`,
      backgroundColor: '#e94560',
      borderRadius: 4
    }]
  },
  options: {
    indexAxis: 'y',
    responsive: true,
    plugins: { legend: { display: false } },
    scales: {
      x: { ticks: { color: '#888' }, grid: { color: '#1a1a2e' }, beginAtZero: true },
      y: { ticks: { color: '#888' }, grid: { display: false } }
    }
  }
});
</script>
</body>
</html>
`)
	return b.String(), nil
}

func extractDateLabels(rows []store.DateCount) []string {
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = r.Date
	}
	return labels
}

func extractDateCounts(rows []store.DateCount) []int {
	counts := make([]int, len(rows))
	for i, r := range rows {
		counts[i] = r.Count
	}
	return counts
}

func extractChannelLabels(rows []store.ChannelActivityRow) []string {
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = r.ChannelName
	}
	return labels
}

func extractChannelCounts(rows []store.ChannelActivityRow) []int {
	counts := make([]int, len(rows))
	for i, r := range rows {
		counts[i] = r.MessageCount
	}
	return counts
}

func dashTruncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
