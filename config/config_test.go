package config

import "testing"

// TestLoadAttachmentPurgeGraceDays pins the grace-days contract: default 30,
// an explicit 0 as a real setting (orphan-only mode — unlike other knobs,
// zero is valid here and must not fall back), and invalid or negative input
// falling back to the default.
func TestLoadAttachmentPurgeGraceDays(t *testing.T) {
	cases := []struct {
		env  string
		want int
	}{
		{"", 30},   // unset → default
		{"0", 0},   // zero is the orphan-only setting, not "missing"
		{"7", 7},   // explicit value honored
		{"-5", 30}, // negative is nonsense → default
		{"abc", 30},
	}
	for _, c := range cases {
		t.Setenv("ATTACHMENT_PURGE_GRACE_DAYS", c.env)
		if got := Load().AttachmentPurgeGraceDays; got != c.want {
			t.Errorf("ATTACHMENT_PURGE_GRACE_DAYS=%q: got %d want %d", c.env, got, c.want)
		}
	}
}
