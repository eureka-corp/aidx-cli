package usage

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Codex model pricing per 1M tokens (OpenAI)
var codexPricing = map[string]modelPricing{
	"gpt-4o":      {Input: 2.50, Output: 10.00},
	"gpt-4o-mini": {Input: 0.15, Output: 0.60},
	"gpt-4-turbo": {Input: 10.00, Output: 30.00},
	"gpt-4":       {Input: 30.00, Output: 60.00},
	"gpt-5.4":     {Input: 2.50, Output: 10.00},
	"o3":          {Input: 10.00, Output: 40.00},
	"o3-mini":     {Input: 1.10, Output: 4.40},
	"o4-mini":     {Input: 1.10, Output: 4.40},
}

var defaultCodexPricing = modelPricing{Input: 2.50, Output: 10.00}

// ReadCodexUsage reads Codex usage from the SQLite state DB and JSONL sessions.
func ReadCodexUsage() ([]DailyEntry, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	codexDir := filepath.Join(homeDir, ".codex")
	if _, err := os.Stat(codexDir); os.IsNotExist(err) {
		return nil, nil
	}

	// Try SQLite state DB first (has model + tokens_used + timestamp)
	entries, err := readCodexSQLite(codexDir)
	if err == nil && len(entries) > 0 {
		return entries, nil
	}

	// Fallback to JSONL session files
	return readCodexJSONL(codexDir)
}

func readCodexSQLite(codexDir string) ([]DailyEntry, error) {
	// Find the state DB (state_N.sqlite)
	matches, _ := filepath.Glob(filepath.Join(codexDir, "state_*.sqlite"))
	if len(matches) == 0 {
		return nil, fmt.Errorf("no state DB found")
	}

	dbPath := matches[len(matches)-1] // newest
	db, err := sql.Open("sqlite", dbPath+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT model, tokens_used, created_at
		FROM threads
		WHERE tokens_used > 0 AND model IS NOT NULL AND model != ''
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type accumKey struct{ date, model string }
	accum := make(map[accumKey]int64)

	for rows.Next() {
		var model string
		var tokens int64
		var createdAt int64
		if err := rows.Scan(&model, &tokens, &createdAt); err != nil {
			continue
		}
		date := time.Unix(createdAt, 0).Format("2006-01-02")
		key := accumKey{date, model}
		accum[key] += tokens
	}

	if len(accum) == 0 {
		return nil, nil
	}

	dailyMap := make(map[string]*DailyEntry)
	for key, tokens := range accum {
		daily, ok := dailyMap[key.date]
		if !ok {
			daily = &DailyEntry{Date: key.date}
			dailyMap[key.date] = daily
		}

		if !containsStr(daily.Models, key.model) {
			daily.Models = append(daily.Models, key.model)
		}

		// Codex only reports total tokens, split estimate 30/70 input/output
		inputEst := int64(float64(tokens) * 0.30)
		outputEst := tokens - inputEst

		daily.InputTokens += inputEst
		daily.OutputTokens += outputEst
		daily.TotalTokens += tokens

		p, ok := codexPricing[key.model]
		if !ok {
			p = defaultCodexPricing
		}
		cost := p.calculate(inputEst, outputEst, 0, 0)
		daily.CostUSD += cost
		addBreakdown(daily, key.model, cost)
	}

	var entries []DailyEntry
	for _, e := range dailyMap {
		if e.CostUSD > 0 || e.TotalTokens > 0 {
			entries = append(entries, *e)
		}
	}
	return entries, nil
}

// readCodexJSONL is the fallback for older Codex versions that use JSONL
func readCodexJSONL(codexDir string) ([]DailyEntry, error) {
	type codexLogEntry struct {
		Model     string `json:"model"`
		Timestamp string `json:"timestamp"`
		Usage     struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
			TotalTokens  int64 `json:"total_tokens"`
		} `json:"usage"`
		CostUSD float64 `json:"cost_usd"`
	}

	// Scan sessions/ and archived_sessions/ for JSONL files
	var files []string
	for _, subdir := range []string{"sessions", "archived_sessions"} {
		dir := filepath.Join(codexDir, subdir)
		matches, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
		files = append(files, matches...)
	}

	if len(files) == 0 {
		return nil, nil
	}

	dailyMap := make(map[string]*DailyEntry)

	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			continue
		}

		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			var entry codexLogEntry
			if json.Unmarshal(scanner.Bytes(), &entry) != nil {
				continue
			}
			if entry.Timestamp == "" || entry.Model == "" {
				continue
			}

			date := entry.Timestamp[:10]
			daily, ok := dailyMap[date]
			if !ok {
				daily = &DailyEntry{Date: date}
				dailyMap[date] = daily
			}

			if !containsStr(daily.Models, entry.Model) {
				daily.Models = append(daily.Models, entry.Model)
			}

			daily.InputTokens += entry.Usage.InputTokens
			daily.OutputTokens += entry.Usage.OutputTokens
			daily.TotalTokens += entry.Usage.TotalTokens
			daily.CostUSD += entry.CostUSD

			addBreakdown(daily, entry.Model, entry.CostUSD)
		}
		f.Close()
	}

	var entries []DailyEntry
	for _, e := range dailyMap {
		if e.CostUSD > 0 || e.TotalTokens > 0 {
			entries = append(entries, *e)
		}
	}
	return entries, nil
}
