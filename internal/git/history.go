package git

import (
	"bufio"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/sean5446/diggit/internal/db"
)

func AnalyzeHistory(repoPath string, database *sqlx.DB, projectID int64, since, end *time.Time, writer chan<- HistoryResult, lastScanned int64, maxCommitLines int) error {
	cmdArgs := []string{
		"-C", repoPath,
		"log",
		"--numstat",
		"--date-order",
		"--pretty=format:COMMIT|%H|%an|%ae|%ct|%s",
	}

	if end != nil {
		cmdArgs = append(cmdArgs, "--until="+end.Format(time.RFC3339))
	}

	if since != nil {
		cmdArgs = append(cmdArgs, "--since="+since.Format(time.RFC3339))
	} else if lastScanned > 0 {
		cmdArgs = append(cmdArgs, "--since="+strconv.FormatInt(lastScanned, 10))
	}

	cmd := exec.Command("git", cmdArgs...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start git log: %w", err)
	}

	scanner := bufio.NewScanner(stdout)

	var currentCommit db.Commit
	var fileChanges []db.FileChange
	var totalAdditions int
	var totalDeletions int

	flushCurrent := func() {
		if currentCommit.ID != "" && totalAdditions <= maxCommitLines && totalDeletions <= maxCommitLines {
			writer <- HistoryResult{
				Commit:      currentCommit,
				FileChanges: fileChanges,
			}
		}
		currentCommit = db.Commit{}
		fileChanges = []db.FileChange{}
		totalAdditions = 0
		totalDeletions = 0
	}

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "COMMIT|") {
			flushCurrent()

			parts := strings.Split(line, "|")
			if len(parts) < 6 {
				continue
			}

			timestamp, _ := strconv.ParseInt(parts[4], 10, 64)
			authorDate := time.Unix(timestamp, 0).Format("2006-01-02")

			currentCommit = db.Commit{
				ID:          parts[1],
				ProjectID:   projectID,
				AuthorName:  parts[2],
				AuthorEmail: parts[3],
				AuthorTime:  timestamp,
				AuthorDate:  authorDate,
				Message:     parts[5],
			}
			continue
		}

		if strings.TrimSpace(line) == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) == 3 {
			path := fields[2]

			if strings.Contains(path, "node_modules/") ||
				strings.Contains(path, "vendor/") ||
				strings.Contains(path, ".git/") ||
				strings.HasPrefix(path, "dist/") ||
				strings.HasPrefix(path, "build/") {
				continue
			}

			adds := 0
			dels := 0
			if fields[0] != "-" {
				adds, _ = strconv.Atoi(fields[0])
			}
			if fields[1] != "-" {
				dels, _ = strconv.Atoi(fields[1])
			}

			totalAdditions += adds
			totalDeletions += dels

			fileChanges = append(fileChanges, db.FileChange{
				CommitID:  currentCommit.ID,
				ProjectID: projectID,
				Path:      path,
				Additions: adds,
				Deletions: dels,
			})
		}
	}

	flushCurrent()

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error scanning git output: %w", err)
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git command failed: %w", err)
	}

	return nil
}
