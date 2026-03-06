package git

import (
	"github.com/sean5446/diggit/internal/db"
)

type HistoryResult struct {
	Commit      db.Commit
	FileChanges []db.FileChange
}

type SnapshotResult struct {
	Snapshot db.FileSnapshot
}
