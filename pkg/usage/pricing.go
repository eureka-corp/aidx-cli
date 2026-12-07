package usage

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eureka-corp/aidx-cli/pkg/config"
)

const (
	pricingCacheFile = "pricing.json"
	pricingCacheTTL  = 24 * time.Hour
	// LiteLLM publishes model pricing as JSON — same source ccusage uses
	litellmPricingURL = "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json"
)

type pricingCache struct {
	Models    map[string]modelPricing `json:"models"`
	FetchedAt time.Time               `json:"fetched_at"`
}

// LoadPricing loads model pricing from cache or fetches fresh from LiteLLM.
// Falls back to hardcoded defaults if fetch fails.
func LoadPricing() (claude map[string]modelPricing, codex map[string]modelPricing) {
	claude = make(map[string]modelPricing)
	codex = make(map[string]modelPricing)

	// Copy hardcoded defaults first
	for k, v := range claudePricing {
		claude[k] = v
	}
	for k, v := range codexPricing {
		codex[k] = v
	}

	// Try loading from cache
	cachePath := filepath.Join(config.GetDir(), pricingCacheFile)
	if cached, err := loadPricingCache(cachePath); err == nil {
		if time.Since(cached.FetchedAt) < pricingCacheTTL {
			mergePricing(claude, codex, cached.Models)
			return
		}
	}

	// Fetch fresh pricing in background-safe way
	fetched, err := fetchLiteLLMPricing()
	if err != nil {
		return // use defaults
	}

	mergePricing(claude, codex, fetched)

	// Save to cache (best effort)
	_ = savePricingCache(cachePath, &pricingCache{
		Models:    fetched,
		FetchedAt: time.Now(),
	})

	return
}

// liteLLM JSON structure (subset of fields we need)
type litellmModel struct {
	InputCostPerToken              *float64 `json:"input_cost_per_token"`
	OutputCostPerToken             *float64 `json:"output_cost_per_token"`
	CacheCreationInputTokenCost   *float64 `json:"cache_creation_input_token_cost"`
	CacheReadInputTokenCost       *float64 `json:"cache_read_input_token_cost"`
}

func fetchLiteLLMPricing() (map[string]modelPricing, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(litellmPricingURL)
	if err != nil {
		return nil, fmt.Errorf("fetch pricing: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("pricing API returned %d", resp.StatusCode)
	}

	var raw map[string]litellmModel
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse pricing: %w", err)
	}

	result := make(map[string]modelPricing)
	for name, m := range raw {
		if m.InputCostPerToken == nil || m.OutputCostPerToken == nil {
			continue
		}

		// Strip provider prefix (e.g. "anthropic/claude-opus-4-6" → "claude-opus-4-6")
		cleanName := name
		if idx := strings.Index(name, "/"); idx >= 0 {
			cleanName = name[idx+1:]
		}

		p := modelPricing{
			Input:       *m.InputCostPerToken * 1_000_000,
			Output:      *m.OutputCostPerToken * 1_000_000,
		}
		if m.CacheCreationInputTokenCost != nil {
			p.CacheCreate = *m.CacheCreationInputTokenCost * 1_000_000
		}
		if m.CacheReadInputTokenCost != nil {
			p.CacheRead = *m.CacheReadInputTokenCost * 1_000_000
		}

		result[cleanName] = p
	}

	return result, nil
}

func mergePricing(claude, codex, fetched map[string]modelPricing) {
	for name, p := range fetched {
		if strings.Contains(name, "claude") || strings.Contains(name, "haiku") ||
			strings.Contains(name, "sonnet") || strings.Contains(name, "opus") {
			claude[name] = p
		} else if strings.HasPrefix(name, "gpt") || strings.HasPrefix(name, "o3") ||
			strings.HasPrefix(name, "o4") || strings.HasPrefix(name, "o1") {
			codex[name] = p
		}
	}
}

func loadPricingCache(path string) (*pricingCache, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cache pricingCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}
	return &cache, nil
}

func savePricingCache(path string, cache *pricingCache) error {
	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
