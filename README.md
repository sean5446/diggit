# diggit

**Git archaeology for developers.**

diggit is a desktop application that extracts a repository's commit history into SQLite so you can analyze change patterns, hotspots, authorship, and structural drift.

## Features

- Desktop application with native folder picker dialog
- Analyze commit history, file churn, and hotspots
- Authorship and co-change pattern analysis
- Interactive UI with multiple visualizations
- SQL query interface for custom analysis
- File complexity and code health metrics
- Multiple project support with easy switching

## Installation

### Build from source

```bash
# Clone the repository
git clone https://github.com/sean5446/diggit.git
cd diggit

# Build the application
go build -o diggit .

# Run the application
./diggit
```

## Usage

1. Launch the diggit application
2. Click **+ Add Project** to add a new repository
3. Enter a project name and click **Browse** to select a Git repository folder
4. Click **Analyze** to start scanning the repository
5. View the different visualizations using the navigation menu

### Keyboard Shortcuts

- **Ctrl+Enter** - Run SQL query (on Query page)

## Interface

The application provides several views:

- **Heatmap** - GitHub-style commit activity heatmap
- **Timeline** - Activity over time with commit stats and top file hotspots
- **Treemap** - Visual representation of code volume by directory
- **Code Health** - Scatter plot of file complexity vs. size vs. churn (identifies architectural risks)
- **Query** - Run arbitrary SELECT queries against the SQLite database

## Database Schema

| Table | Description |
|-------|-------------|
| `projects` | Registered projects with scan metadata |
| `commits` | Commit metadata (hash, author, date, message) |
| `file_changes` | Per-commit file changes with additions/deletions |
| `files_snapshot` | Current state of files (line count, complexity, extension) |
| `treemap_data` | Aggregated data for treemap visualization |
| `health_data` | Aggregated data for code health analysis |

### Key Indexes

- `idx_file_changes_path` - Query by file path
- `idx_commits_project_date` - Query commits by project and date range
- `idx_commits_time` - Time-based commit queries

## Development

### Project Structure

```
diggit/
├── frontend/           # Frontend assets (HTML, CSS, JS)
│   ├── index.html
│   ├── css/
│   └── js/
├── app.go              # Wails app bindings
├── main.go             # Application entry point
├── internal/           # Internal packages
│   ├── api/
│   ├── db/
│   └── git/
└── cmd/                # CLI tool (optional)
```
