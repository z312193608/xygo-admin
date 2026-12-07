package cron

import "testing"

func TestValidatePattern(t *testing.T) {
	valid := []string{
		"0 */5 * * * *",
		"0 0 3 * * *",
		"# * * * * *",
		"@every 1m",
		"@daily",
	}
	for _, p := range valid {
		if err := ValidatePattern(p); err != nil {
			t.Errorf("pattern %q should be accepted, got %v", p, err)
		}
	}

	invalid := []string{
		"",
		"not a pattern",
		"* * *",
		"60 * * * * *", // 秒超出 0-59
		"0 60 * * * *", // 分超出 0-59
		"0 0 24 * * *", // 时超出 0-23
		"0 0 0 32 * *", // 日超出 1-31
		"0 0 0 * 13 *", // 月超出 1-12
	}
	for _, p := range invalid {
		if err := ValidatePattern(p); err == nil {
			t.Errorf("pattern %q should be rejected", p)
		}
	}
}
