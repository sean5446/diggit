package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/sean5446/diggit/internal/db"
)

type Server struct {
	db *sqlx.DB
}

func NewServer(db *sqlx.DB) *Server {
	return &Server{db: db}
}

func (s *Server) Start(addr string) error {
	http.HandleFunc("/api/projects", s.logger(s.handleProjects))
	http.HandleFunc("/api/stats", s.logger(s.handleStats))
	http.HandleFunc("/api/hotspots", s.logger(s.handleHotspots))
	http.HandleFunc("/api/health", s.logger(s.handleHealth))
	http.HandleFunc("/api/activity", s.logger(s.handleActivity))
	http.HandleFunc("/api/treemap", s.logger(s.handleTreemap))
	http.HandleFunc("/api/query", s.logger(s.handleQuery))

	http.Handle("/", http.FileServer(http.Dir("web")))

	log.Printf("Server listening on %s", addr)
	return http.ListenAndServe(addr, nil)
}

func (s *Server) logger(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s %s", r.RemoteAddr, r.Method, r.URL)
		h(w, r)
	}
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	var projects []db.Project
	err := s.db.Select(&projects, "SELECT * FROM projects ORDER BY name ASC")
	if err != nil {
		log.Printf("Error fetching projects: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(projects)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")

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
		WHERE 1=1
	`

	params := map[string]interface{}{}

	if projectID != "" {
		query += " AND c.project_id = :project_id"
		params["project_id"] = projectID
	}
	if start != "" {
		query += " AND c.author_date >= :start"
		params["start"] = start
	}
	if end != "" {
		query += " AND c.author_date <= :end"
		params["end"] = end
	}

	rows, err := s.db.NamedQuery(query, params)
	if err != nil {
		log.Printf("Error fetching stats: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	if rows.Next() {
		if err := rows.StructScan(&stats); err != nil {
			log.Printf("Error scanning stats row: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	json.NewEncoder(w).Encode(stats)
}

func (s *Server) handleHotspots(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")

	type Hotspot struct {
		Path      string `db:"path" json:"path"`
		Additions int    `db:"additions" json:"additions"`
		Deletions int    `db:"deletions" json:"deletions"`
		Commits   int    `db:"commits" json:"commits"`
	}

	var hotspots []Hotspot
	query := `
		SELECT 
			fc.path, 
			SUM(fc.additions) as additions,
			SUM(fc.deletions) as deletions,
			COUNT(DISTINCT fc.commit_id) as commits
		FROM file_changes fc
	`

	params := map[string]interface{}{}

	if start != "" || end != "" {
		query += " JOIN commits c ON fc.commit_id = c.id AND fc.project_id = c.project_id WHERE 1=1 "
		if start != "" {
			query += " AND c.author_date >= :start"
			params["start"] = start
		}
		if end != "" {
			query += " AND c.author_date <= :end"
			params["end"] = end
		}
	} else {
		query += " WHERE 1=1 "
	}

	if projectID != "" {
		query += " AND fc.project_id = :project_id"
		params["project_id"] = projectID
	}
	query += " GROUP BY fc.path ORDER BY commits DESC LIMIT 50"

	rows, err := s.db.NamedQuery(query, params)
	if err != nil {
		log.Printf("Error fetching hotspots: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var h Hotspot
		if err := rows.StructScan(&h); err != nil {
			log.Printf("Error scanning hotspot row: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		hotspots = append(hotspots, h)
	}
	json.NewEncoder(w).Encode(hotspots)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		http.Error(w, "project_id is required", http.StatusBadRequest)
		return
	}

	type HealthNode struct {
		Path       string `db:"path" json:"path"`
		LineCount  int    `db:"line_count" json:"line_count"`
		Complexity int    `db:"complexity" json:"complexity"`
		Commits    int    `db:"commits" json:"commits"`
	}

	var nodes []HealthNode
	query := `SELECT path, line_count, complexity, commits FROM health_data WHERE project_id = ?`

	err := s.db.Select(&nodes, query, projectID)
	if err != nil {
		log.Printf("Error fetching health data: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(nodes)
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	type Activity struct {
		Date      string `db:"date" json:"date"`
		Commits   int    `db:"commits" json:"commits"`
		Additions int    `db:"additions" json:"additions"`
		Deletions int    `db:"deletions" json:"deletions"`
	}

	query := `
		SELECT 
			c.author_date as date,
			COUNT(DISTINCT c.id) as commits,
			COALESCE(SUM(fc.additions), 0) as additions,
			COALESCE(SUM(fc.deletions), 0) as deletions
		FROM commits c
		LEFT JOIN file_changes fc ON fc.commit_id = c.id AND fc.project_id = c.project_id
		WHERE 1=1
	`
	var params []interface{}
	if projectID != "" {
		query += " AND c.project_id = ?"
		params = append(params, projectID)
	}
	query += " GROUP BY c.author_date ORDER BY date ASC LIMIT 365"

	var activity []Activity
	err := s.db.Select(&activity, query, params...)
	if err != nil {
		log.Printf("Error fetching activity: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(activity)
}

type Node struct {
	Name     string           `json:"name"`
	Children []*Node          `json:"children,omitempty"`
	Value    []int            `json:"value,omitempty"` // [LOC, Churn/Commits]
	childMap map[string]*Node // in-memory map for fast lookup
}

func (s *Server) handleTreemap(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		log.Printf("Treemap error: project_id is required")
		http.Error(w, "project_id is required", http.StatusBadRequest)
		return
	}

	type Row struct {
		Path      string `db:"path"`
		LineCount int    `db:"line_count"`
		Commits   int    `db:"commits"`
		Additions int    `db:"additions"`
		Deletions int    `db:"deletions"`
	}

	var rows []Row
	query := `SELECT path, line_count, commits, additions, deletions FROM treemap_data WHERE project_id = ?`

	if err := s.db.Select(&rows, query, projectID); err != nil {
		log.Printf("Error fetching treemap data: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	root := &Node{Name: "root", childMap: make(map[string]*Node)}

	// Build tree using map for O(1) child lookup
	for _, row := range rows {
		parts := strings.Split(row.Path, "/")
		current := root
		for i, part := range parts {
			isLast := i == len(parts)-1
			if current.childMap == nil {
				current.childMap = make(map[string]*Node)
			}

			child, ok := current.childMap[part]
			if !ok {
				child = &Node{
					Name:     part,
					childMap: make(map[string]*Node),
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

	aggregateValues(root)

	json.NewEncoder(w).Encode(root)
}

func aggregateValues(node *Node) []int {
	if node.Value != nil && len(node.Children) == 0 {
		return node.Value
	}

	total := [4]int{0, 0, 0, 0}
	for _, child := range node.Children {
		childVals := aggregateValues(child)
		if len(childVals) == 4 {
			total[0] += childVals[0] // LOC
			total[1] += childVals[1] // Commits
			total[2] += childVals[2] // Additions
			total[3] += childVals[3] // Deletions
		}
	}
	node.Value = total[:]
	return total[:]
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		http.Error(w, "Query cannot be empty", http.StatusBadRequest)
		return
	}

	// Validate query starts with SELECT
	upperQuery := strings.ToUpper(query)
	if !strings.HasPrefix(upperQuery, "SELECT") {
		http.Error(w, "Only SELECT queries are allowed", http.StatusBadRequest)
		return
	}

	rows, err := s.db.Queryx(query)
	if err != nil {
		log.Printf("Query error: %v", err)
		http.Error(w, fmt.Sprintf("Query error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		http.Error(w, fmt.Sprintf("Columns error: %v", err), http.StatusInternalServerError)
		return
	}

	type resultRow map[string]interface{}
	var results []resultRow

	for rows.Next() {
		row := make(resultRow)
		if err := rows.MapScan(row); err != nil {
			log.Printf("Row scan error: %v", err)
			continue
		}
		results = append(results, row)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"columns": columns,
		"rows":    results,
	})
}
