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

func TestLoadBackupSettings(t *testing.T) {
	t.Setenv("DB_PATH", "/srv/wo/workoverlord.db")
	c := Load()
	if c.BackupDir != "/srv/wo/backups" || c.BackupIntervalHours != 24 || c.BackupKeep != 14 {
		t.Fatalf("defaults: %+v", c)
	}
	t.Setenv("DB_PATH", ":memory:")
	if got := Load().BackupDir; got != ".workoverlord-backups" {
		t.Fatalf("memory backup dir: %q", got)
	}
	t.Setenv("DB_PATH", "/srv/wo/workoverlord.db")
	t.Setenv("BACKUP_DIR", "/mnt/backups")
	t.Setenv("BACKUP_INTERVAL_HOURS", "6")
	t.Setenv("BACKUP_KEEP", "7")
	c = Load()
	if c.BackupDir != "/mnt/backups" || c.BackupIntervalHours != 6 || c.BackupKeep != 7 {
		t.Fatalf("overrides: %+v", c)
	}
	t.Setenv("BACKUP_INTERVAL_HOURS", "0")
	t.Setenv("BACKUP_KEEP", "0")
	c = Load()
	if c.BackupIntervalHours != 0 || c.BackupKeep != 0 {
		t.Fatalf("zero values must be honored: %+v", c)
	}
	t.Setenv("BACKUP_INTERVAL_HOURS", "-1")
	t.Setenv("BACKUP_KEEP", "-2")
	c = Load()
	if c.BackupIntervalHours != 24 || c.BackupKeep != 14 {
		t.Fatalf("invalid values fall back: %+v", c)
	}
}
