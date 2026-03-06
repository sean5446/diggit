package git

import (
	"fmt"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

type DBWriter struct {
	db             *sqlx.DB
	historyChan    chan HistoryResult
	snapshotChan   chan SnapshotResult
	done           chan error
	wg             sync.WaitGroup
	commitCount    int
	snapshotCount  int
	startTime      time.Time
}

func NewDBWriter(database *sqlx.DB) *DBWriter {
	return &DBWriter{
		db:           database,
		historyChan:  make(chan HistoryResult, 1000),
		snapshotChan: make(chan SnapshotResult, 1000),
		done:         make(chan error, 1),
		startTime:    time.Now(),
	}
}

func (w *DBWriter) HistoryChannel() chan<- HistoryResult {
	return w.historyChan
}

func (w *DBWriter) SnapshotChannel() chan<- SnapshotResult {
	return w.snapshotChan
}

func (w *DBWriter) Start() {
	w.wg.Add(1)
	go w.run()
}

func (w *DBWriter) Stop() error {
	w.wg.Wait()
	return <-w.done
}

func (w *DBWriter) run() {
	defer w.wg.Done()
	
	// Create a single transaction for batching
	tx, err := w.db.Beginx()
	if err != nil {
		w.done <- err
		return
	}

	commitStmt, err := tx.PrepareNamed(`
		INSERT OR IGNORE INTO commits (id, project_id, author_name, author_email, author_time, author_date, message)
		VALUES (:id, :project_id, :author_name, :author_email, :author_time, :author_date, :message)
	`)
	if err != nil {
		tx.Rollback()
		w.done <- err
		return
	}

	fileStmt, err := tx.PrepareNamed(`
		INSERT OR IGNORE INTO file_changes (commit_id, project_id, path, additions, deletions)
		VALUES (:commit_id, :project_id, :path, :additions, :deletions)
	`)
	if err != nil {
		tx.Rollback()
		w.done <- err
		return
	}

	snapStmt, err := tx.PrepareNamed(`
		INSERT INTO files_snapshot (project_id, path, line_count, complexity, extension)
		VALUES (:project_id, :path, :line_count, :complexity, :extension)
	`)
	if err != nil {
		tx.Rollback()
		w.done <- err
		return
	}

	batchSize := 0
	const maxBatch = 500

	commitTransaction := func() error {
		if batchSize == 0 {
			return nil
		}
		
		commitStmt.Close()
		fileStmt.Close()
		snapStmt.Close()
		
		err := tx.Commit()
		if err != nil {
			return err
		}
		
		tx, err = w.db.Beginx()
		if err != nil {
			return err
		}

		commitStmt, err = tx.PrepareNamed(`
			INSERT OR IGNORE INTO commits (id, project_id, author_name, author_email, author_time, author_date, message)
			VALUES (:id, :project_id, :author_name, :author_email, :author_time, :author_date, :message)
		`)
		if err != nil {
			return err
		}

		fileStmt, err = tx.PrepareNamed(`
			INSERT OR IGNORE INTO file_changes (commit_id, project_id, path, additions, deletions)
			VALUES (:commit_id, :project_id, :path, :additions, :deletions)
		`)
		if err != nil {
			return err
		}

		snapStmt, err = tx.PrepareNamed(`
			INSERT INTO files_snapshot (project_id, path, line_count, complexity, extension)
			VALUES (:project_id, :path, :line_count, :complexity, :extension)
		`)
		if err != nil {
			return err
		}
		
		batchSize = 0
		return nil
	}

	// Process until both channels are closed
	historyOpen, snapshotOpen := true, true
	
	for historyOpen || snapshotOpen {
		select {
		case h, ok := <-w.historyChan:
			if !ok {
				historyOpen = false
				w.historyChan = nil // disable this case
				continue
			}
			
			w.commitCount++
			batchSize++
			
			_, err := commitStmt.Exec(h.Commit)
			if err != nil {
				fmt.Printf("Error inserting commit: %v\n", err)
			}
			
			for _, fc := range h.FileChanges {
				_, err := fileStmt.Exec(fc)
				if err != nil {
					fmt.Printf("Error inserting file change: %v\n", err)
				}
			}
			
			if w.commitCount%50 == 0 {
				elapsed := time.Since(w.startTime).Seconds()
				rate := float64(w.commitCount) / elapsed
				fmt.Printf("[History] DB Wrote %d commits (%.1f commits/sec). Date: %s\n", 
					w.commitCount, rate, h.Commit.AuthorDate)
			}
			
		case s, ok := <-w.snapshotChan:
			if !ok {
				snapshotOpen = false
				w.snapshotChan = nil // disable this case
				continue
			}
			
			w.snapshotCount++
			batchSize++
			
			_, err := snapStmt.Exec(s.Snapshot)
			if err != nil {
				fmt.Printf("Error inserting snapshot: %v\n", err)
			}
			
			if w.snapshotCount%100 == 0 {
				elapsed := time.Since(w.startTime).Seconds()
				rate := float64(w.snapshotCount) / elapsed
				fmt.Printf("[Snapshot] DB Wrote %d files (%.1f files/sec). File: %s\n", 
					w.snapshotCount, rate, s.Snapshot.Path)
			}
		}

		if batchSize >= maxBatch {
			if err := commitTransaction(); err != nil {
				w.done <- err
				return
			}
		}
	}

	// Final commit
	if err := commitTransaction(); err != nil {
		w.done <- err
		return
	}
	
	// Important: Actually close the transaction so the lock is released!
	tx.Commit()
	
	w.done <- nil
}
