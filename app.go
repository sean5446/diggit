package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/jmoiron/sqlx"
	"github.com/sean5446/diggit/internal/db"
	"github.com/sean5446/diggit/internal/git"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx           context.Context
	db            *sqlx.DB
	analysisMutex sync.Mutex
	isAnalyzing   bool
	progress      AnalysisProgress
}

type AnalysisProgress struct {
	Status       string  `json:"status"`
	Percent      float64 `json:"percent"`
	Message      string  `json:"message"`
	Commits      int     `json:"commits"`
	Files        int     `json:"files"`
	TotalCommits int     `json:"total_commits"`
}

func NewApp() *App {
	return &App{}
}

func (a *App) OnStartup(ctx context.Context) {
	a.ctx = ctx

	execPath, err := os.Executable()
	if err != nil {
		log.Fatalf("Failed to get executable path: %v", err)
	}
	execDir := filepath.Dir(execPath)

	dbPaths := []string{
		filepath.Join(execDir, "diggit.db"),
		"diggit.db",
		filepath.Join(execDir, "..", "diggit.db"),
	}

	var dbPath string
	for _, p := range dbPaths {
		absPath, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if _, err := os.Stat(absPath); err == nil {
			dbPath = absPath
			break
		}
	}

	if dbPath == "" {
		dbPath = filepath.Join(execDir, "diggit.db")
	}

	log.Printf("Database path: %s", dbPath)

	database, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}

	if err := db.InitSchema(database); err != nil {
		log.Fatalf("Failed to initialize schema: %v", err)
	}

	a.db = database
	runtime.WindowSetTitle(ctx, "diggit - Git Archaeology")
}

func (a *App) OnShutdown(ctx context.Context) {
	if a.db != nil {
		a.db.Close()
	}
}

func (a *App) SelectFolder() (string, error) {
	selection, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Git Repository",
	})
	return selection, err
}

func (a *App) GetProjects() ([]db.Project, error) {
	var projects []db.Project
	err := a.db.Select(&projects, "SELECT * FROM projects ORDER BY name ASC")
	log.Printf("GetProjects: found %d projects, err: %v", len(projects), err)
	fmt.Printf("GetProjects: found %d projects, err: %v\n", len(projects), err)
	return projects, err
	return projects, err
}

func (a *App) DeleteProject(projectID int64) error {
	_, err := a.db.Exec("DELETE FROM files_snapshot WHERE project_id = ?", projectID)
	if err != nil {
		return err
	}
	_, err = a.db.Exec("DELETE FROM file_changes WHERE project_id = ?", projectID)
	if err != nil {
		return err
	}
	_, err = a.db.Exec("DELETE FROM commits WHERE project_id = ?", projectID)
	if err != nil {
		return err
	}
	_, err = a.db.Exec("DELETE FROM projects WHERE id = ?", projectID)
	return err
}

func (a *App) GetAnalysisProgress() AnalysisProgress {
	return a.progress
}

func (a *App) AnalyzeProject(projectName, repoPath string) error {
	a.analysisMutex.Lock()
	if a.isAnalyzing {
		a.analysisMutex.Unlock()
		return fmt.Errorf("analysis already in progress")
	}
	a.isAnalyzing = true
	a.analysisMutex.Unlock()

	a.progress = AnalysisProgress{
		Status:  "starting",
		Percent: 0,
		Message: "Starting analysis...",
	}

	go func() {
		defer func() {
			a.analysisMutex.Lock()
			a.isAnalyzing = false
			a.analysisMutex.Unlock()
		}()

		projectID, err := db.GetOrCreateProject(a.db, projectName, repoPath, nil, nil)
		if err != nil {
			a.progress = AnalysisProgress{
				Status:  "error",
				Percent: 0,
				Message: fmt.Sprintf("Failed to create project: %v", err),
			}
			runtime.EventsEmit(a.ctx, "analysis-progress", a.progress)
			return
		}

		_, err = a.db.Exec("DELETE FROM files_snapshot WHERE project_id = ?", projectID)
		if err != nil {
			a.progress = AnalysisProgress{
				Status:  "error",
				Percent: 0,
				Message: fmt.Sprintf("Failed to clear snapshots: %v", err),
			}
			runtime.EventsEmit(a.ctx, "analysis-progress", a.progress)
			return
		}

		a.progress = AnalysisProgress{
			Status:  "analyzing",
			Percent: 10,
			Message: "Analyzing commit history...",
		}
		runtime.EventsEmit(a.ctx, "analysis-progress", a.progress)

		writer := git.NewDBWriter(a.db)
		writer.Start()

		historyErrChan := make(chan error, 1)
		snapshotErrChan := make(chan error, 1)

		go func() {
			err := git.AnalyzeHistory(repoPath, a.db, projectID, nil, nil, writer.HistoryChannel(), 0, 40000)
			close(writer.HistoryChannel())
			historyErrChan <- err
		}()

		go func() {
			err := git.AnalyzeSnapshot(repoPath, a.db, projectID, nil, writer.SnapshotChannel())
			close(writer.SnapshotChannel())
			snapshotErrChan <- err
		}()

		historyErr := <-historyErrChan
		if historyErr != nil {
			log.Printf("History analysis failed: %v", historyErr)
		}

		snapshotErr := <-snapshotErrChan
		if snapshotErr != nil {
			log.Printf("Snapshot analysis failed: %v", snapshotErr)
		}

		if err := writer.Stop(); err != nil {
			log.Printf("Database writer failed: %v", err)
		}

		a.progress = AnalysisProgress{
			Status:  "populating",
			Percent: 80,
			Message: "Populating visualizations...",
		}
		runtime.EventsEmit(a.ctx, "analysis-progress", a.progress)

		var wg sync.WaitGroup
		wg.Add(2)

		go func() {
			defer wg.Done()
			if err := db.PopulateTreemapData(a.db, projectID); err != nil {
				log.Printf("Warning: failed to populate treemap data: %v", err)
			}
		}()

		go func() {
			defer wg.Done()
			if err := db.PopulateHealthData(a.db, projectID); err != nil {
				log.Printf("Warning: failed to populate health data: %v", err)
			}
		}()

		wg.Wait()

		if err := db.UpdateLastScanned(a.db, projectID); err != nil {
			log.Printf("Warning: failed to update last_scanned: %v", err)
		}

		a.progress = AnalysisProgress{
			Status:  "complete",
			Percent: 100,
			Message: "Analysis complete!",
		}
		runtime.EventsEmit(a.ctx, "analysis-progress", a.progress)
	}()

	return nil
}

func (a *App) GetStats(projectID int64) (map[string]interface{}, error) {
	var stats struct {
		CommitCount  int `db:"commit_count" json:"commit_count"`
		AuthorCount  int `db:"author_count" json:"author_count"`
		ActiveDays   int `db:"active_days" json:"active_days"`
		FilesTouched int `db:"files_touched" json:"files_touched"`
		Additions    int `db:"additions" json:"additions"`
		Deletions    int `db:"deletions" json:"deletions"`
	}

	query := `
		SELECT 
			COUNT(DISTINCT c.id) as commit_count, 
			COUNT(DISTINCT c.author_email) as author_count,
			COUNT(DISTINCT c.author_date) as active_days,
			COUNT(DISTINCT fc.path) as files_touched,
			COALESCE(SUM(fc.additions), 0) as additions,
			COALESCE(SUM(fc.deletions), 0) as deletions
		FROM commits c
		LEFT JOIN file_changes fc ON c.id = fc.commit_id AND c.project_id = fc.project_id
		WHERE c.project_id = ?
	`

	err := a.db.Get(&stats, query, projectID)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"commit_count":  stats.CommitCount,
		"author_count":  stats.AuthorCount,
		"active_days":   stats.ActiveDays,
		"files_touched": stats.FilesTouched,
		"additions":     stats.Additions,
		"deletions":     stats.Deletions,
	}, nil
}

type Hotspot struct {
	Path      string `db:"path" json:"path"`
	Additions int    `db:"additions" json:"additions"`
	Deletions int    `db:"deletions" json:"deletions"`
	Commits   int    `db:"commits" json:"commits"`
}

func (a *App) GetHotspots(projectID int64) ([]Hotspot, error) {
	query := `
		SELECT 
			fc.path, 
			SUM(fc.additions) as additions,
			SUM(fc.deletions) as deletions,
			COUNT(DISTINCT fc.commit_id) as commits
		FROM file_changes fc
		WHERE fc.project_id = ?
		GROUP BY fc.path 
		ORDER BY commits DESC 
		LIMIT 50
	`

	var hotspots []Hotspot
	err := a.db.Select(&hotspots, query, projectID)
	return hotspots, err
}

type HealthNode struct {
	Path       string `db:"path" json:"path"`
	LineCount  int    `db:"line_count" json:"line_count"`
	Complexity int    `db:"complexity" json:"complexity"`
	Commits    int    `db:"commits" json:"commits"`
}

func (a *App) GetHealth(projectID int64) ([]HealthNode, error) {
	query := `SELECT path, line_count, complexity, commits FROM health_data WHERE project_id = ?`

	var nodes []HealthNode
	err := a.db.Select(&nodes, query, projectID)
	return nodes, err
}

type Activity struct {
	Date      string `db:"date" json:"date"`
	Commits   int    `db:"commits" json:"commits"`
	Additions int    `db:"additions" json:"additions"`
	Deletions int    `db:"deletions" json:"deletions"`
}

func (a *App) GetActivity(projectID int64) ([]Activity, error) {
	query := `
		SELECT 
			c.author_date as date,
			COUNT(DISTINCT c.id) as commits,
			COALESCE(SUM(fc.additions), 0) as additions,
			COALESCE(SUM(fc.deletions), 0) as deletions
		FROM commits c
		LEFT JOIN file_changes fc ON fc.commit_id = c.id AND fc.project_id = c.project_id
		WHERE c.project_id = ?
		GROUP BY c.author_date 
		ORDER BY date ASC 
		LIMIT 365
	`

	var activity []Activity
	err := a.db.Select(&activity, query, projectID)
	return activity, err
}

type TreemapNode struct {
	Name     string         `json:"name"`
	Children []*TreemapNode `json:"children,omitempty"`
	Value    []int          `json:"value,omitempty"`
	childMap map[string]*TreemapNode
}

func (a *App) GetTreemap(projectID int64) (*TreemapNode, error) {
	type Row struct {
		Path      string `db:"path"`
		LineCount int    `db:"line_count"`
		Commits   int    `db:"commits"`
		Additions int    `db:"additions"`
		Deletions int    `db:"deletions"`
	}

	var rows []Row
	query := `SELECT path, line_count, commits, additions, deletions FROM treemap_data WHERE project_id = ?`

	err := a.db.Select(&rows, query, projectID)
	if err != nil {
		return nil, err
	}

	root := &TreemapNode{Name: "root", childMap: make(map[string]*TreemapNode)}

	for _, row := range rows {
		parts := splitPath(row.Path)
		current := root
		for i, part := range parts {
			isLast := i == len(parts)-1
			if current.childMap == nil {
				current.childMap = make(map[string]*TreemapNode)
			}

			child, ok := current.childMap[part]
			if !ok {
				child = &TreemapNode{
					Name:     part,
					childMap: make(map[string]*TreemapNode),
				}
				if isLast {
					child.Value = []int{row.LineCount, row.Commits, row.Additions, row.Deletions}
				}
				current.Children = append(current.Children, child)
				current.childMap[part] = child
			}
			current = child
		}
	}

	aggregateTreemapValues(root)
	return root, nil
}

func splitPath(path string) []string {
	if path == "" {
		return []string{}
	}
	return split(path, "/")
}

func split(s, sep string) []string {
	if s == "" {
		return []string{}
	}
	var result []string
	start := 0
	for i := 0; i <= len(s)-len(sep); i++ {
		if s[i:i+len(sep)] == sep {
			result = append(result, s[start:i])
			start = i + len(sep)
		}
	}
	result = append(result, s[start:])
	return result
}

func aggregateTreemapValues(node *TreemapNode) []int {
	if node.Value != nil && len(node.Children) == 0 {
		return node.Value
	}

	total := [4]int{0, 0, 0, 0}
	for _, child := range node.Children {
		childVals := aggregateTreemapValues(child)
		if len(childVals) == 4 {
			total[0] += childVals[0]
			total[1] += childVals[1]
			total[2] += childVals[2]
			total[3] += childVals[3]
		}
	}
	node.Value = total[:]
	return total[:]
}

func (a *App) RunQuery(projectID int64, query string) (map[string]interface{}, error) {
	rows, err := a.db.Queryx(query)
	if err != nil {
		return map[string]interface{}{
			"error": err.Error(),
		}, nil
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return map[string]interface{}{
			"error": err.Error(),
		}, nil
	}

	type resultRow map[string]interface{}
	var results []resultRow

	for rows.Next() {
		row := make(resultRow)
		if err := rows.MapScan(row); err != nil {
			continue
		}
		results = append(results, row)
	}

	return map[string]interface{}{
		"columns": columns,
		"rows":    results,
	}, nil
}
