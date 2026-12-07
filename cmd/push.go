package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"

	"github.com/logrusorgru/aurora/v3"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/eureka-corp/aidx-cli/pkg/output"
	"github.com/eureka-corp/aidx-cli/pkg/usage"
)

type submitRequest struct {
	Entries    []submitEntry      `json:"entries"`
	Collector  map[string]string  `json:"collector,omitempty"`
	Source     string             `json:"source"`
	DeviceID   string             `json:"device_id"`
	DeviceName string             `json:"device_name,omitempty"`
}

type submitEntry struct {
	Date string           `json:"date"`
	Data usage.DailyEntry `json:"data"`
}

type submitResponse struct {
	Results []submitResult `json:"results"`
	Errors  []string       `json:"errors,omitempty"`
}

type submitResult struct {
	Date       string  `json:"date"`
	PostURL    string  `json:"post_url"`
	Action     string  `json:"action"`
	DailyTotal float64 `json:"daily_total,omitempty"`
}

var pushCmd = &cobra.Command{
	Use:   "push",
	Short: "Submit your AI usage data",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Support "aidx push all" as alias for "aidx push --all"
		if len(args) == 1 && args[0] == "all" {
			_ = cmd.Flags().Set("all", "true")
		}
		return runPush(cmd)
	},
}

func init() {
	pushCmd.Flags().String("date", "", "Specific date (YYYY-MM-DD)")
	pushCmd.Flags().Int("days", 1, "Number of days to sync (max 365)")
	pushCmd.Flags().Bool("all", false, "Sync all available data")
	pushCmd.Flags().Bool("dry-run", false, "Preview without submitting")
	rootCmd.AddCommand(pushCmd)
}

func runPush(cmd *cobra.Command) error {
	token := viper.GetString("token")
	if token == "" {
		return fmt.Errorf("not logged in — run 'aidx login' first")
	}

	au := aurora.NewAurora(true)
	date, _ := cmd.Flags().GetString("date")
	days, _ := cmd.Flags().GetInt("days")
	all, _ := cmd.Flags().GetBool("all")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	if all {
		days = 365
	}

	fmt.Println(au.Faint("Collecting usage data..."))
	fmt.Println()

	// Read from both sources
	claudeData, claudeErr := usage.ReadClaudeUsage(date, days)
	codexData, codexErr := usage.ReadCodexUsage()

	collector := make(map[string]string)

	if claudeErr == nil && len(claudeData) > 0 {
		fmt.Printf("  %s Claude Code: %d day(s)\n", output.IconSuccess, len(claudeData))
		collector["claude"] = "ccusage"
	} else {
		fmt.Printf("  %s Claude Code: no data\n", au.Faint("-"))
	}

	if codexErr == nil && len(codexData) > 0 {
		fmt.Printf("  %s Codex: %d day(s)\n", output.IconSuccess, len(codexData))
		collector["codex"] = "aidx-codex-native-v1"
	} else {
		fmt.Printf("  %s Codex: no data\n", au.Faint("-"))
	}

	// Merge
	entries := usage.MergeEntries(claudeData, codexData)
	if len(entries) == 0 {
		fmt.Println()
		fmt.Println(au.Yellow("No usage data found."))
		return nil
	}

	// Sort by date
	sort.Slice(entries, func(i, j int) bool { return entries[i].Date < entries[j].Date })

	fmt.Printf("\n%s %d day(s) to sync:\n\n", au.Bold("→"), len(entries))
	for _, e := range entries {
		models := ""
		for i, m := range e.Models {
			if i > 0 {
				models += ", "
			}
			models += m
		}
		fmt.Printf("  %s  $%.2f  %s\n", e.Date, e.CostUSD, models)
	}

	if dryRun {
		fmt.Println(au.Faint("\nDry run — nothing submitted."))
		return nil
	}

	fmt.Println(au.Faint("\nSubmitting..."))

	// Build request
	submitEntries := make([]submitEntry, len(entries))
	for i, e := range entries {
		submitEntries[i] = submitEntry{Date: e.Date, Data: e}
	}

	reqBody := submitRequest{
		Entries:    submitEntries,
		Collector:  collector,
		Source:     "cli",
		DeviceID:   viper.GetString("device_id"),
		DeviceName: viper.GetString("device_name"),
	}

	body, _ := json.Marshal(reqBody)
	apiURL := getAPIURL()

	req, err := http.NewRequest("POST", apiURL+"/api/usage/submit", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var errResp struct{ Error string `json:"error"` }
		json.NewDecoder(resp.Body).Decode(&errResp)
		return fmt.Errorf("API error (%d): %s", resp.StatusCode, errResp.Error)
	}

	var result submitResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	fmt.Println()
	for _, r := range result.Results {
		icon := "+"
		if r.Action == "updated" {
			icon = "~"
		}
		costStr := ""
		if r.DailyTotal > 0 {
			costStr = fmt.Sprintf(" $%.2f", r.DailyTotal)
		}
		fmt.Printf("  %s %s%s %s\n", au.Green(icon), r.Date, costStr, au.Faint(r.PostURL))
	}

	if len(result.Errors) > 0 {
		fmt.Println()
		for _, e := range result.Errors {
			fmt.Printf("  %s %s\n", au.Red(output.IconError), e)
		}
	}

	fmt.Printf("\n%s Done — %d day(s) synced.\n", output.IconSuccess, len(result.Results))
	return nil
}
