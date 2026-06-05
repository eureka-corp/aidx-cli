package usage

// MergeEntries merges Claude and Codex usage entries by date.
func MergeEntries(claude, codex []DailyEntry) []DailyEntry {
	byDate := make(map[string]*DailyEntry)

	for i := range claude {
		e := claude[i]
		byDate[e.Date] = &e
	}

	for _, e := range codex {
		existing, ok := byDate[e.Date]
		if !ok {
			copy := e
			byDate[e.Date] = &copy
			continue
		}

		// Merge models (deduplicate)
		modelSet := make(map[string]bool)
		for _, m := range existing.Models {
			modelSet[m] = true
		}
		for _, m := range e.Models {
			if !modelSet[m] {
				existing.Models = append(existing.Models, m)
			}
		}

		existing.InputTokens += e.InputTokens
		existing.OutputTokens += e.OutputTokens
		existing.CacheCreationTokens += e.CacheCreationTokens
		existing.CacheReadTokens += e.CacheReadTokens
		existing.TotalTokens += e.TotalTokens
		existing.CostUSD += e.CostUSD

		// Merge breakdowns
		for _, bd := range e.ModelBreakdown {
			found := false
			for i, ebd := range existing.ModelBreakdown {
				if ebd.Model == bd.Model {
					existing.ModelBreakdown[i].CostUSD += bd.CostUSD
					found = true
					break
				}
			}
			if !found {
				existing.ModelBreakdown = append(existing.ModelBreakdown, bd)
			}
		}
	}

	result := make([]DailyEntry, 0, len(byDate))
	for _, e := range byDate {
		result = append(result, *e)
	}
	return result
}
