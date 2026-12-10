package repository

import (
	"context"
	"io"
)

// DatabaseBackup is an optional port implemented by stores that can produce a
// consistent point-in-time snapshot of their database. The SQLite adapter uses
// VACUUM INTO; memory stores do not implement it.
type DatabaseBackup interface {
	BackupDatabase(ctx context.Context, w io.Writer) error
}
