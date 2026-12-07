package cmd

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/logrusorgru/aurora/v3"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/eureka-corp/aidx-cli/pkg/config"
	"github.com/eureka-corp/aidx-cli/pkg/output"
)

type profileResponse struct {
	Username       string `json:"username"`
	DisplayName    string `json:"display_name"`
	Level          int    `json:"level"`
	FollowerCount  int    `json:"follower_count"`
	FollowingCount int    `json:"following_count"`
	Stats          struct {
		TotalDays     int     `json:"total_days"`
		TotalCost     float64 `json:"total_cost"`
		TotalTokens   int64   `json:"total_tokens"`
		TotalSessions int     `json:"total_sessions"`
	} `json:"stats"`
}

type contribResponse struct {
	Streak        int            `json:"streak"`
	Contributions []contribDay   `json:"contributions"`
	Models        []modelCostRow `json:"models"`
}

type contribDay struct {
	Date    string  `json:"date"`
	CostUSD float64 `json:"cost_usd"`
}

type modelCostRow struct {
	Model   string  `json:"model"`
	CostUSD float64 `json:"cost_usd"`
}

type leaderboardResponse struct {
	Entries  []leaderboardEntry `json:"entries"`
	UserRank *int               `json:"user_rank,omitempty"`
}

type leaderboardEntry struct {
	UserID    string  `json:"user_id"`
	Username  string  `json:"username"`
	TotalCost float64 `json:"total_cost"`
	Rank      *int    `json:"rank"`
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show your current stats",
	RunE: func(_ *cobra.Command, _ []string) error {
		return runStatus()
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

func runStatus() error {
	token := viper.GetString("token")
	if token == "" {
		return fmt.Errorf("not logged in — run 'aidx login' first")
	}

	au := aurora.NewAurora(true)
	apiURL := getAPIURL()
	username := viper.GetString("username")

	if username == "" {
		me, err := fetchJSON[profileResponse](apiURL+"/api/users/me", token)
		if err != nil {
			return fmt.Errorf("fetch profile: %w", err)
		}
		if me.Username == "" {
			fmt.Println()
			fmt.Printf("  %s Set a username first at %s\n", au.Yellow(output.IconWarning), au.Cyan(apiURL+"/settings"))
			fmt.Println()
			return nil
		}
		username = me.Username
		viper.Set("username", username)
		_ = config.Save()
	}

	profile, err := fetchJSON[profileResponse](apiURL+"/api/users/"+username, token)
	if err != nil {
		return fmt.Errorf("fetch profile: %w", err)
	}

	contrib, err := fetchJSON[contribResponse](apiURL+"/api/users/"+username+"/contributions", token)
	if err != nil {
		return fmt.Errorf("fetch contributions: %w", err)
	}

	// Header
	streakStr := fmt.Sprintf("%dd", contrib.Streak)
	if contrib.Streak > 0 {
		streakStr = "🔥 " + streakStr
	}

	fmt.Println()
	fmt.Printf("  %s · %s · Lv %s · %s · %s tokens\n",
		au.Bold("aidx"),
		au.Cyan("@"+profile.Username),
		au.Cyan(fmt.Sprintf("%d", profile.Level)),
		au.Yellow(streakStr),
		formatTokens(profile.Stats.TotalTokens),
	)
	fmt.Println()

	// Weekly bar chart
	weekDays := buildWeekData(contrib.Contributions)
	if len(weekDays) > 0 {
		printWeekChart(au, weekDays)
		fmt.Println()
	}

	// Model breakdown
	if len(contrib.Models) > 0 {
		printModelBreakdown(au, contrib.Models)
		fmt.Println()
	}

	// Leaderboard snippet
	lb, lbErr := fetchJSON[leaderboardResponse](apiURL+"/api/leaderboard?period=week&limit=50", token)
	if lbErr == nil && lb != nil {
		printLeaderboardSnippet(au, lb, username)
	}

	fmt.Println()
	return nil
}

// --- bar chart ---

type dayBar struct {
	label string
	cost  float64
	bold  bool
}

func buildWeekData(contributions []contribDay) []dayBar {
	if len(contributions) == 0 {
		return nil
	}

	byDate := make(map[string]float64)
	for _, c := range contributions {
		byDate[c.Date] = c.CostUSD
	}

	dayNames := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	now := time.Now()
	today := now.Format("2006-01-02")

	var bars []dayBar
	for i := 6; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		ds := d.Format("2006-01-02")
		bars = append(bars, dayBar{
			label: dayNames[d.Weekday()],
			cost:  byDate[ds],
			bold:  ds == today,
		})
	}
	return bars
}

func printWeekChart(au aurora.Aurora, days []dayBar) {
	maxCost := 0.0
	weekTotal := 0.0
	for _, d := range days {
		if d.cost > maxCost {
			maxCost = d.cost
		}
		weekTotal += d.cost
	}

	// Right-aligned layout like straude: label + bar + right-aligned cost
	totalWidth := 70
	labelWidth := 5
	costWidth := 10
	maxBarWidth := totalWidth - labelWidth - costWidth - 4

	// Header
	headerLeft := "LAST 7 DAYS"
	headerRight := fmt.Sprintf("$%.2f this week", weekTotal)
	headerPad := totalWidth - len(headerLeft) - len(headerRight)
	if headerPad < 2 {
		headerPad = 2
	}
	fmt.Printf("  %s%s%s\n", au.Bold(headerLeft), strings.Repeat(" ", headerPad), au.Bold(headerRight))

	for i, d := range days {
		barLen := 0
		if maxCost > 0 {
			barLen = int(math.Round(float64(maxBarWidth) * d.cost / maxCost))
		}
		if barLen < 1 && d.cost > 0 {
			barLen = 1
		}

		bar := au.Index(135, strings.Repeat("▄", barLen)).String()
		costStr := fmt.Sprintf("$%.2f", d.cost)

		label := fmt.Sprintf("%-*s", labelWidth, d.label)
		if d.bold {
			label = au.Bold(label).String()
			costStr = au.Bold(costStr).String()
		} else {
			label = au.Faint(label).String()
		}

		// Right-align cost
		rightPad := totalWidth - labelWidth - barLen - len(fmt.Sprintf("$%.2f", d.cost))
		if rightPad < 1 {
			rightPad = 1
		}

		if d.cost > 0 {
			fmt.Printf("  %s%s%s%s\n", label, bar, strings.Repeat(" ", rightPad), costStr)
		} else {
			fmt.Printf("  %s\n", label)
		}

		_ = i
	}
}

// --- model breakdown ---

// Color palette for models (distinct ANSI 256 colors)
var modelColors = []uint8{135, 75, 214, 48, 209, 117, 168, 229}

func shortModelName(model string) string {
	replacer := strings.NewReplacer(
		"claude-opus-4-6", "Claude Opus",
		"claude-sonnet-4-6", "Claude Sonnet 4.6",
		"claude-sonnet-4-5-20250929", "Claude Sonnet",
		"claude-haiku-4-5-20251001", "Claude Haiku",
		"claude-opus-4-5", "Claude Opus 4.5",
		"claude-sonnet-4-5", "Claude Sonnet",
		"claude-haiku-4-5", "Claude Haiku",
	)
	result := replacer.Replace(model)
	if result == model {
		// Unknown model — clean up
		result = strings.TrimPrefix(result, "claude-")
		if len(result) > 20 {
			result = result[:20]
		}
	}
	return result
}

func printModelBreakdown(au aurora.Aurora, models []modelCostRow) {
	fmt.Printf("  %s\n", au.Bold("MODELS"))

	totalCost := 0.0
	for _, m := range models {
		totalCost += m.CostUSD
	}
	if totalCost == 0 {
		return
	}

	// Top two models get named labels above the bar (like straude)
	if len(models) >= 2 {
		name1 := au.Index(modelColors[0], shortModelName(models[0].Model)).String()
		name2 := au.Index(modelColors[1], shortModelName(models[1].Model)).String()
		gap := 60 - len(shortModelName(models[0].Model)) - len(shortModelName(models[1].Model))
		if gap < 2 {
			gap = 2
		}
		fmt.Printf("  %s%s%s\n", name1, strings.Repeat(" ", gap), name2)
	}

	// Proportional bar
	totalBarWidth := 60
	var barParts []string
	for i, m := range models {
		color := modelColors[i%len(modelColors)]
		barWidth := int(math.Round(float64(totalBarWidth) * m.CostUSD / totalCost))
		if barWidth < 1 && m.CostUSD > 0 {
			barWidth = 1
		}
		barParts = append(barParts, au.Index(color, strings.Repeat("█", barWidth)).String())
	}
	fmt.Printf("  %s\n", strings.Join(barParts, ""))

	// Percentage labels for top two under the bar
	if len(models) >= 2 {
		pct1 := fmt.Sprintf("%.0f%%", models[0].CostUSD/totalCost*100)
		pct2 := fmt.Sprintf("%.0f%%", models[1].CostUSD/totalCost*100)
		gap := 60 - len(pct1) - len(pct2)
		if gap < 2 {
			gap = 2
		}
		fmt.Printf("  %s%s%s\n", au.Faint(pct1), strings.Repeat(" ", gap), au.Faint(pct2))
	}

	fmt.Println()

	// Detailed breakdown in 2 columns
	colWidth := 35
	for i := 0; i < len(models); i += 2 {
		left := formatModelLine(au, models[i], totalCost, i)
		right := ""
		if i+1 < len(models) {
			right = formatModelLine(au, models[i+1], totalCost, i+1)
		}
		// Pad left column
		leftPlain := fmt.Sprintf("  ● %-16s %3.0f%%  %s",
			shortModelName(models[i].Model),
			models[i].CostUSD/totalCost*100,
			formatCostShort(models[i].CostUSD),
		)
		pad := colWidth - len(leftPlain)
		if pad < 1 {
			pad = 1
		}
		fmt.Printf("  %s%s%s\n", left, strings.Repeat(" ", pad), right)
	}
}

func formatModelLine(au aurora.Aurora, m modelCostRow, total float64, idx int) string {
	color := modelColors[idx%len(modelColors)]
	pct := m.CostUSD / total * 100
	dot := au.Index(color, "●").String()
	name := shortModelName(m.Model)
	return fmt.Sprintf("%s %-14s %s  %s",
		dot,
		name,
		au.Faint(fmt.Sprintf("%3.0f%%", pct)),
		au.Bold(formatCostShort(m.CostUSD)),
	)
}

func formatCostShort(usd float64) string {
	if usd >= 1000 {
		return fmt.Sprintf("$%.1fk", usd/1000)
	}
	if usd >= 10 {
		return fmt.Sprintf("$%.0f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}

// --- leaderboard ---

func printLeaderboardSnippet(au aurora.Aurora, lb *leaderboardResponse, myUsername string) {
	if len(lb.Entries) == 0 {
		return
	}

	myIdx := -1
	for i, e := range lb.Entries {
		if e.Username == myUsername {
			myIdx = i
			break
		}
	}

	if myIdx < 0 {
		return
	}

	start := myIdx - 1
	if start < 0 {
		start = 0
	}
	end := myIdx + 2
	if end > len(lb.Entries) {
		end = len(lb.Entries)
	}

	nearby := lb.Entries[start:end]
	sort.Slice(nearby, func(i, j int) bool {
		ri, rj := 999, 999
		if nearby[i].Rank != nil {
			ri = *nearby[i].Rank
		}
		if nearby[j].Rank != nil {
			rj = *nearby[j].Rank
		}
		return ri < rj
	})

	for _, e := range nearby {
		rank := 0
		if e.Rank != nil {
			rank = *e.Rank
		}

		if e.Username == myUsername {
			fmt.Printf("  %s %s  %-18s  %s\n",
				au.Index(135, output.IconArrow),
				au.Bold(fmt.Sprintf("#%d", rank)),
				au.Bold(e.Username),
				au.Bold(fmt.Sprintf("$%.2f", e.TotalCost)),
			)
		} else {
			fmt.Printf("    %s  %-18s  $%.2f\n",
				au.Faint(fmt.Sprintf("#%d", rank)),
				e.Username,
				e.TotalCost,
			)
		}
	}
}

// --- helpers ---

func formatTokens(n int64) string {
	if n >= 1_000_000_000 {
		return fmt.Sprintf("%.1fB", float64(n)/1_000_000_000)
	}
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}

func fetchJSON[T any](url, token string) (*T, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API returned %d", resp.StatusCode)
	}

	var result T
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}
