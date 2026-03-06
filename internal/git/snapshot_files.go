package git

import (
	"archive/tar"
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/sean5446/diggit/internal/db"
)

func AnalyzeSnapshot(repoPath string, database *sqlx.DB, projectID int64, end *time.Time, writer chan<- SnapshotResult) error {
	commitHash, err := resolveCommit(repoPath, end)
	if err != nil {
		return err
	}

	cmd := exec.Command("git", "-C", repoPath, "archive", commitHash)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	tr := tar.NewReader(stdout)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		if header.Typeflag != tar.TypeReg {
			continue
		}

		path := header.Name

		if shouldSkip(path) {
			continue
		}

		// Skip very large files (optional safety)
		if header.Size > 5_000_000 {
			continue
		}

		var buf bytes.Buffer
		if _, err := io.Copy(&buf, tr); err != nil {
			continue
		}

		data := buf.Bytes()

		if isBinary(data) {
			continue
		}

		stats := analyzeFileContent(data)

		writer <- SnapshotResult{
			Snapshot: db.FileSnapshot{
				ProjectID:  projectID,
				Path:       path,
				LineCount:  stats.Lines,
				Complexity: stats.Semicolons,
				Extension:  filepath.Ext(path),
			},
		}
	}

	return cmd.Wait()
}

func resolveCommit(repoPath string, end *time.Time) (string, error) {
	if end != nil {
		cmd := exec.Command("git", "-C", repoPath,
			"log", "--until="+end.Format(time.RFC3339),
			"-1", "--format=%H")

		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("failed to find commit at end date: %w", err)
		}
		return strings.TrimSpace(string(out)), nil
	}

	cmd := exec.Command("git", "-C", repoPath, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get HEAD: %w", err)
	}

	return strings.TrimSpace(string(out)), nil
}

func shouldSkip(path string) bool {
	return strings.Contains(path, "node_modules/") ||
		strings.Contains(path, "vendor/") ||
		strings.Contains(path, ".git/") ||
		strings.HasSuffix(path, ".jar") ||
		strings.HasPrefix(path, "dist/") ||
		strings.HasPrefix(path, "out/") ||
		strings.HasPrefix(path, "build/")
}

type fileStats struct {
	Lines      int
	Semicolons int
}

func isBinary(data []byte) bool {
	for i := 0; i < len(data) && i < 1024; i++ {
		if data[i] == 0 {
			return true
		}
	}
	return false
}

func analyzeFileContent(data []byte) fileStats {
	stats := fileStats{}
	scanner := bufio.NewScanner(bytes.NewReader(data))

	for scanner.Scan() {
		line := scanner.Bytes()
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}

		stats.Lines++

		for i := 0; i < len(line); i++ {
			if line[i] == ';' {
				stats.Semicolons++
			}
		}
	}

	return stats
}
