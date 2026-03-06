package db

import (
	"os"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

type Project struct {
	ID          int64   `db:"id" json:"id"`
	Name        string  `db:"name" json:"name"`
	Path        string  `db:"path" json:"path"`
	Since       *string `db:"since" json:"since"`
	End         *string `db:"end" json:"end"`
	LastScanned *int64  `db:"last_scanned" json:"last_scanned"`
}

type Commit struct {
	ID          string `db:"id" json:"id"`
	ProjectID   int64  `db:"project_id" json:"project_id"`
	AuthorName  string `db:"author_name" json:"author_name"`
	AuthorEmail string `db:"author_email" json:"author_email"`
	AuthorTime  int64  `db:"author_time" json:"author_time"`
	AuthorDate  string `db:"author_date" json:"author_date"`
	Message     string `db:"message" json:"message"`
}

type FileChange struct {
	CommitID  string `db:"commit_id"`
	ProjectID int64  `db:"project_id"`
	Path      string `db:"path"`
	Additions int    `db:"additions"`
	Deletions int    `db:"deletions"`
}

type FileSnapshot struct {
	ProjectID  int64  `db:"project_id"`
	Path       string `db:"path"`
	LineCount  int    `db:"line_count"`
	Complexity int    `db:"complexity"`
	Extension  string `db:"extension"`
}

func Open(path string) (*sqlx.DB, error) {
	db, err := sqlx.Connect("sqlite", path)
	if err != nil {
		return nil, err
	}

	// Enable WAL mode to allow concurrent reads and writes, and optimize sync for bulk ingestion
	_, err = db.Exec("PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL;")
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	return db, nil
}

func InitSchema(db *sqlx.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS projects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT UNIQUE,
		path TEXT,
		since TEXT,
		end TEXT,
		last_scanned INTEGER
	);

	CREATE TABLE IF NOT EXISTS commits (
		id TEXT,
		project_id INTEGER,
		author_name TEXT,
		author_email TEXT,
		author_time INTEGER,
		message TEXT,
		author_date TEXT,
		PRIMARY KEY (id, project_id),
		FOREIGN KEY(project_id) REFERENCES projects(id)
	);

	CREATE TABLE IF NOT EXISTS file_changes (
		commit_id TEXT,
		project_id INTEGER,
		path TEXT,
		additions INTEGER,
		deletions INTEGER,
		PRIMARY KEY (commit_id, path, project_id),
		FOREIGN KEY(commit_id, project_id) REFERENCES commits(id, project_id)
	);

	CREATE TABLE IF NOT EXISTS files_snapshot (
		project_id INTEGER,
		path TEXT,
		line_count INTEGER,
		complexity INTEGER,
		extension TEXT,
		PRIMARY KEY (project_id, path),
		FOREIGN KEY(project_id) REFERENCES projects(id)
	);

	CREATE TABLE IF NOT EXISTS treemap_data (
		project_id INTEGER,
		path TEXT,
		line_count INTEGER,
		commits INTEGER,
		additions INTEGER,
		deletions INTEGER,
		PRIMARY KEY (project_id, path),
		FOREIGN KEY(project_id) REFERENCES projects(id)
	);

	CREATE TABLE IF NOT EXISTS health_data (
		project_id INTEGER,
		path TEXT,
		line_count INTEGER,
		complexity INTEGER,
		commits INTEGER,
		PRIMARY KEY (project_id, path),
		FOREIGN KEY(project_id) REFERENCES projects(id)
	);

	CREATE INDEX IF NOT EXISTS idx_file_changes_path ON file_changes(path);
	CREATE INDEX IF NOT EXISTS idx_file_changes_project ON file_changes(project_id);
	CREATE INDEX IF NOT EXISTS idx_file_changes_commit_project ON file_changes(commit_id, project_id);
	CREATE INDEX IF NOT EXISTS idx_commits_time ON commits(author_time);
	CREATE INDEX IF NOT EXISTS idx_commits_project ON commits(project_id);
	CREATE INDEX IF NOT EXISTS idx_commits_project_date ON commits(project_id, author_date);
	CREATE INDEX IF NOT EXISTS idx_treemap_project ON treemap_data(project_id);
	CREATE INDEX IF NOT EXISTS idx_health_project ON health_data(project_id);
	`
	_, err := db.Exec(schema)
	return err
}

func Clear(db *sqlx.DB) error {
	_, err := db.Exec("DELETE FROM files_snapshot; DELETE FROM file_changes; DELETE FROM commits; DELETE FROM projects;")
	return err
}

func DeleteDB(path string) error {
	files := []string{
		path,
		path + "-shm",
		path + "-wal",
	}

	for _, f := range files {
		if _, err := os.Stat(f); err == nil {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	return nil
}

func GetOrCreateProject(database *sqlx.DB, name, path string, since, end *string) (int64, error) {
	var id int64
	err := database.Get(&id, "SELECT id FROM projects WHERE name = ?", name)
	if err == nil {
		// Update existing project with new parameters if needed
		_, err = database.Exec("UPDATE projects SET since = ?, end = ?, path = ? WHERE id = ?", since, end, path, id)
		return id, err
	}

	res, err := database.Exec("INSERT INTO projects (name, path, since, end) VALUES (?, ?, ?, ?)", name, path, since, end)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateLastScanned(database *sqlx.DB, projectID int64) error {
	now := time.Now().Unix()
	_, err := database.Exec("UPDATE projects SET last_scanned = ? WHERE id = ?", now, projectID)
	return err
}

func GetLastScanned(database *sqlx.DB, projectID int64) (int64, error) {
	var lastScanned *int64
	err := database.Get(&lastScanned, "SELECT last_scanned FROM projects WHERE id = ?", projectID)
	if err != nil {
		return 0, err
	}
	if lastScanned == nil {
		return 0, nil
	}
	return *lastScanned, nil
}

func PopulateTreemapData(db *sqlx.DB, projectID int64) error {
	_, err := db.Exec("DELETE FROM treemap_data WHERE project_id = ?", projectID)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		INSERT INTO treemap_data (project_id, path, line_count, commits, additions, deletions)
		SELECT 
			fs.project_id,
			fs.path,
			fs.line_count,
			COUNT(DISTINCT fc.commit_id) AS commits,
			COALESCE(SUM(fc.additions), 0) AS additions,
			COALESCE(SUM(fc.deletions), 0) AS deletions
		FROM files_snapshot fs
		LEFT JOIN file_changes fc 
			ON fc.path = fs.path AND fc.project_id = fs.project_id
		WHERE fs.project_id = ?
		GROUP BY fs.path, fs.line_count
	`, projectID)

	return err
}

func PopulateHealthData(db *sqlx.DB, projectID int64) error {
	_, err := db.Exec("DELETE FROM health_data WHERE project_id = ?", projectID)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		INSERT INTO health_data (project_id, path, line_count, complexity, commits)
		SELECT 
			fs.project_id,
			fs.path,
			fs.line_count,
			fs.complexity,
			COUNT(DISTINCT fc.commit_id) AS commits
		FROM files_snapshot fs
		LEFT JOIN file_changes fc 
			ON fc.path = fs.path AND fc.project_id = fs.project_id
		WHERE fs.project_id = ? AND fs.line_count > 0
		GROUP BY fs.path, fs.line_count, fs.complexity
	`, projectID)

	return err
}
