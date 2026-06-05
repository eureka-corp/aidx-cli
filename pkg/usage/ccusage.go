package usage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type DailyEntry struct {
	Date                string           `json:"date"`
	Models              []string         `json:"models"`
	InputTokens         int64            `json:"inputTokens"`
	OutputTokens        int64            `json:"outputTokens"`
	CacheCreationTokens int64            `json:"cacheCreationTokens"`
	CacheReadTokens     int64            `json:"cacheReadTokens"`
	TotalTokens         int64            `json:"totalTokens"`
	CostUSD             float64          `json:"costUSD"`
	ModelBreakdown      []ModelBreakdown `json:"modelBreakdown,omitempty"`
}

type ModelBreakdown struct {
	Model   string  `json:"model"`
	CostUSD float64 `json:"cost_usd"`
}

// Claude model pricing per 1M tokens
type modelPricing struct {
	Input       float64
	Output      float64
	CacheCreate float64
	CacheRead   float64
}

var claudePricing = map[string]modelPricing{
	"claude-opus-4-6":            {Input: 15, Output: 75, CacheCreate: 18.75, CacheRead: 1.50},
	"claude-sonnet-4-6":          {Input: 3, Output: 15, CacheCreate: 3.75, CacheRead: 0.30},
	"claude-sonnet-4-5-20250929": {Input: 3, Output: 15, CacheCreate: 3.75, CacheRead: 0.30},
	"claude-haiku-4-5-20251001":  {Input: 0.80, Output: 4, CacheCreate: 1.00, CacheRead: 0.08},
	"claude-opus-4-5-20250220":   {Input: 15, Output: 75, CacheCreate: 18.75, CacheRead: 1.50},
}

var defaultPricing = modelPricing{Input: 3, Output: 15, CacheCreate: 3.75, CacheRead: 0.30}

func (p modelPricing) calculate(input, output, cacheCreate, cacheRead int64) float64 {
	return float64(input)/1e6*p.Input +
		float64(output)/1e6*p.Output +
		float64(cacheCreate)/1e6*p.CacheCreate +
		float64(cacheRead)/1e6*p.CacheRead
}

// Claude Code JSONL log entry
type claudeLogEntry struct {
	Type    string `json:"type"`
	Message *struct {
		Model string `json:"model"`
		Usage *struct {
			InputTokens              int64 `json:"input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
	Timestamp string `json:"timestamp"`
}

// ReadClaudeUsage reads Claude Code usage directly from ~/.claude/ log files.
func ReadClaudeUsage(date string, days int) ([]DailyEntry, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("home dir: %w", err)
	}

	claudeDir := filepath.Join(homeDir, ".claude", "projects")
	if _, err := os.Stat(claudeDir); os.IsNotExist(err) {
		return nil, nil
	}

	// Load dynamic pricing (cached 24h from LiteLLM)
	dynamicClaude, _ := LoadPricing()
	for k, v := range dynamicClaude {
		claudePricing[k] = v
	}

	since := resolveSince(date, days)
	sinceStr := since.Format("2006-01-02")

	// Collect session JSONL files, skip subagents/plugins
	var files []string
	_ = filepath.Walk(claudeDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() {
				name := info.Name()
				if name == "subagents" || strings.Contains(name, "plugin") || strings.Contains(name, "vercel") {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".jsonl") || strings.Contains(path, "skill") || strings.Contains(path, "plugin") {
			return nil
		}
		if info.ModTime().Before(since.AddDate(0, 0, -1)) {
			return nil
		}
		files = append(files, path)
		return nil
	})

	type accumKey struct{ date, model string }
	type accumVal struct{ input, output, cacheCreate, cacheRead int64 }
	accum := make(map[accumKey]*accumVal)

	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 512*1024), 512*1024)

		for scanner.Scan() {
			var entry claudeLogEntry
			if json.Unmarshal(scanner.Bytes(), &entry) != nil {
				continue
			}
			if entry.Type != "assistant" || entry.Message == nil || entry.Message.Usage == nil {
				continue
			}
			if entry.Timestamp == "" || entry.Message.Model == "" {
				continue
			}
			// Skip synthetic/test models
			if strings.HasPrefix(entry.Message.Model, "<") {
				continue
			}
			entryDate := entry.Timestamp[:10]
			if entryDate < sinceStr {
				continue
			}

			key := accumKey{entryDate, entry.Message.Model}
			v, ok := accum[key]
			if !ok {
				v = &accumVal{}
				accum[key] = v
			}
			u := entry.Message.Usage
			v.input += u.InputTokens
			v.output += u.OutputTokens
			v.cacheCreate += u.CacheCreationInputTokens
			v.cacheRead += u.CacheReadInputTokens
		}
		f.Close()
	}

	// Aggregate into daily entries
	dailyMap := make(map[string]*DailyEntry)
	for key, tok := range accum {
		daily, ok := dailyMap[key.date]
		if !ok {
			daily = &DailyEntry{Date: key.date}
			dailyMap[key.date] = daily
		}

		if !containsStr(daily.Models, key.model) {
			daily.Models = append(daily.Models, key.model)
		}

		daily.InputTokens += tok.input
		daily.OutputTokens += tok.output
		daily.CacheCreationTokens += tok.cacheCreate
		daily.CacheReadTokens += tok.cacheRead
		daily.TotalTokens += tok.input + tok.output + tok.cacheCreate + tok.cacheRead

		p, ok := claudePricing[key.model]
		if !ok {
			p = defaultPricing
		}
		cost := p.calculate(tok.input, tok.output, tok.cacheCreate, tok.cacheRead)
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

func addBreakdown(daily *DailyEntry, model string, cost float64) {
	for i, bd := range daily.ModelBreakdown {
		if bd.Model == model {
			daily.ModelBreakdown[i].CostUSD += cost
			return
		}
	}
	daily.ModelBreakdown = append(daily.ModelBreakdown, ModelBreakdown{Model: model, CostUSD: cost})
}

func containsStr(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func resolveSince(date string, days int) time.Time {
	if date != "" {
		t, err := time.Parse("2006-01-02", date)
		if err == nil {
			return t
		}
	}
	if days > 0 {
		return time.Now().AddDate(0, 0, -days)
	}
	return time.Now().AddDate(0, 0, -1)
}
