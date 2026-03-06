let projects = [];
let mainChart = null;
let heatmapChart = null;
let treemapChart = null;
let healthChart = null;
let currentProject = "";
let currentSort = { column: 'commits', direction: 'desc' };
let isAnalyzing = false;

const projectCache = {};

function debounce(func, wait) {
    let timeout;
    return function executedFunction(...args) {
        const later = () => {
            clearTimeout(timeout);
            func(...args);
        };
        clearTimeout(timeout);
        timeout = setTimeout(later, wait);
    };
}

function getProjectCache(projectId) {
    if (!projectCache[projectId]) {
        projectCache[projectId] = {
            activity: null,
            hotspots: null,
            stats: null,
            health: null,
            treemap: null
        };
    }
    return projectCache[projectId];
}

function showPage(page) {
    if (!currentProject) {
        showProjectModal();
        return;
    }

    const cache = getProjectCache(currentProject);

    document.querySelectorAll('#heatmap-page, #timeline-page, #health-page, #treemap-page, #query-page').forEach(p => p.classList.add('hidden'));
    document.getElementById(page + '-page').classList.remove('hidden');

    if (page === 'health') {
        loadHealth().then(() => {
            setTimeout(() => { if (healthChart) healthChart.resize(); }, 0);
        });
    } else if (page === 'heatmap') {
        loadActivity().then(() => {
            initHeatmap();
            setTimeout(() => { if (heatmapChart) heatmapChart.resize(); }, 0);
        });
    } else if (page === 'timeline') {
        loadActivity().then(() => {
            initMainChart();
            const zoom = mainChart ? mainChart.getOption().dataZoom[0] : null;
            let hotspotPromise;
            let statPromise;
            if (zoom && zoom.startValue !== undefined) {
                const startDate = cache.activity[Math.floor(zoom.startValue)]?.date;
                const endDate = cache.activity[Math.ceil(zoom.endValue)]?.date;
                hotspotPromise = loadHotspots(startDate, endDate);
                statPromise = loadStats(startDate, endDate);
            } else {
                hotspotPromise = loadHotspots();
                statPromise = loadStats();
            }
            return Promise.all([hotspotPromise, statPromise]);
        });
    } else if (page === 'treemap') {
        loadTreemap().then(() => {
            setTimeout(() => { if (treemapChart) treemapChart.resize(); }, 0);
        });
    } else if (page === 'query') {
    }
}

async function loadProjects() {
    try {
        projects = await window.go.main.App.GetProjects();
        renderProjectList();
        renderProjectSelector();
        
        if (projects.length > 0 && !currentProject) {
            currentProject = +projects[0].id;
            const selector = document.getElementById('project-selector');
            if (selector) selector.value = currentProject;
            showPage('heatmap');
        } else if (currentProject) {
             currentProject = +currentProject;
             const selector = document.getElementById('project-selector');
             if (selector) selector.value = currentProject;
        }
    } catch (e) {
        console.error("Failed to load projects", e);
    }
}

function renderProjectList() {
    const container = document.getElementById('existing-projects');
    container.innerHTML = '';
    
    if (projects.length === 0) {
        container.innerHTML = '<p style="color: #666; font-style: italic;">No projects yet. Add a new project to get started.</p>';
        return;
    }
    
    projects.forEach(p => {
        const item = document.createElement('div');
        item.className = 'project-item';
        item.onclick = () => selectProject(p.id);
        item.innerHTML = `
            <div class="project-info">
                <div class="project-name">${p.name}</div>
                <div class="project-path">${p.path}</div>
            </div>
            <button class="delete-btn" onclick="event.stopPropagation(); deleteProject(${p.id})">Delete</button>
        `;
        container.appendChild(item);
    });
}

function renderProjectSelector() {
    const selector = document.getElementById('project-selector');
    if (!selector) return;
    selector.innerHTML = '';
    projects.forEach(p => {
        const option = document.createElement('option');
        option.value = p.id;
        option.textContent = p.name;
        if (p.id == currentProject) option.selected = true;
        selector.appendChild(option);
    });
}

function showProjectModal() {
    document.getElementById('project-modal').classList.remove('hidden');
    document.getElementById('project-list-section').classList.remove('hidden');
    document.getElementById('new-project-section').classList.add('hidden');
    document.getElementById('analyze-progress').classList.add('hidden');
    loadProjects();
}

function closeProjectModal() {
    document.getElementById('project-modal').classList.add('hidden');
}

function showNewProjectForm() {
    document.getElementById('project-list-section').classList.add('hidden');
    document.getElementById('new-project-section').classList.remove('hidden');
    document.getElementById('project-name').value = '';
    document.getElementById('repo-path').value = '';
    document.getElementById('analyze-progress').classList.add('hidden');
}

function showProjectList() {
    document.getElementById('project-list-section').classList.remove('hidden');
    document.getElementById('new-project-section').classList.add('hidden');
}

async function selectFolder() {
    try {
        const folder = await window.go.main.App.SelectFolder();
        if (folder) {
            document.getElementById('repo-path').value = folder;
        }
    } catch (e) {
        console.error("Failed to select folder", e);
    }
}

async function analyzeProject() {
    const name = document.getElementById('project-name').value.trim();
    const path = document.getElementById('repo-path').value.trim();
    
    if (!name || !path) {
        alert('Please enter a project name and select a repository folder');
        return;
    }
    
    isAnalyzing = true;
    document.getElementById('analyze-btn').disabled = true;
    document.getElementById('analyze-progress').classList.remove('hidden');
    document.getElementById('progress-bar').style.width = '0%';
    document.getElementById('progress-message').textContent = 'Starting analysis...';
    
    try {
        await window.go.main.App.AnalyzeProject(name, path);
        
        setTimeout(async () => {
            await loadProjects();
            const newProject = projects.find(p => p.name === name);
            if (newProject) {
                currentProject = newProject.id;
                closeProjectModal();
                showPage('heatmap');
            }
            isAnalyzing = false;
            document.getElementById('analyze-btn').disabled = false;
        }, 1000);
    } catch (e) {
        console.error("Failed to analyze project", e);
        alert('Failed to analyze project: ' + e.message);
        isAnalyzing = false;
        document.getElementById('analyze-btn').disabled = false;
    }
}

function selectProject(projectId) {
    currentProject = parseInt(projectId, 10);
    closeProjectModal();
    const selector = document.getElementById('project-selector');
    if (selector) selector.value = currentProject;
    const activePage = document.querySelector('div:not(.hidden)[id$="-page"]');
    if (activePage) {
        const page = activePage.id.split('-')[0];
        showPage(page);
    } else {
        showPage('heatmap');
    }
}

async function deleteProject(projectId) {
    if (!confirm('Are you sure you want to delete this project?')) {
        return;
    }
    
    try {
        await window.go.main.App.DeleteProject(projectId);
        if (currentProject === projectId) {
            currentProject = "";
            mainChart = null;
            heatmapChart = null;
            treemapChart = null;
            healthChart = null;
        }
        await loadProjects();
        
        if (projects.length > 0 && !currentProject) {
            selectProject(projects[0].id);
        }
    } catch (e) {
        console.error("Failed to delete project", e);
        alert('Failed to delete project: ' + e.message);
    }
}

function onProjectChange() {
    const selector = document.getElementById('project-selector');
    currentProject = parseInt(selector.value, 10);
    const activePage = document.querySelector('div:not(.hidden)[id$="-page"]').id.split('-')[0];
    showPage(activePage);
}

async function loadStats(start, end) {
    if (!currentProject) return;
    const cache = getProjectCache(currentProject);
    try {
        const stats = await window.go.main.App.GetStats(currentProject);
        cache.stats = stats;
        
        document.getElementById('commit-count').innerText = stats.commit_count;
        document.getElementById('contributor-count').innerText = stats.author_count;
        document.getElementById('active-days-count').innerText = stats.active_days;
        document.getElementById('files-touched-count').innerText = stats.files_touched;
        
        const linesChanged = document.getElementById('lines-changed-count');
        linesChanged.innerHTML = `<span style="color:green">+${stats.additions}</span> / <span style="color:red">-${stats.deletions}</span>`;
    } catch (e) { console.error("Failed to load stats", e); }
}

async function loadHotspots(start, end) {
    if (!currentProject) return;
    const cache = getProjectCache(currentProject);
    try {
        cache.hotspots = await window.go.main.App.GetHotspots(currentProject);
        renderHotspots();
    } catch (e) { console.error("Failed to load hotspots", e); }
}

function renderHotspots() {
    const cache = getProjectCache(currentProject);
    const hotspotData = cache.hotspots;
    if (!hotspotData) return;
    
    const tbody = document.querySelector('#hotspots-table tbody');
    tbody.innerHTML = '';
    
    const filterInput = document.getElementById('hotspots-filter');
    const filterStr = filterInput ? filterInput.value : '';
    const filters = filterStr.split(',').map(s => s.trim()).filter(s => s);
    const excludes = filters.filter(f => f.startsWith('!')).map(f => f.slice(1));
    const includes = filters.filter(f => !f.startsWith('!'));

    const filteredData = hotspotData.filter(h => {
        for (let ex of excludes) {
            if (h.path.includes(ex)) return false;
        }
        if (includes.length > 0) {
            let matched = false;
            for (let inc of includes) {
                if (h.path.includes(inc)) {
                    matched = true;
                    break;
                }
            }
            if (!matched) return false;
        }
        return true;
    });
    
    const sorted = [...filteredData].sort((a, b) => {
        let valA = a[currentSort.column];
        let valB = b[currentSort.column];
        if (typeof valA === 'string') return currentSort.direction === 'asc' ? valA.localeCompare(valB) : valB.localeCompare(valA);
        return currentSort.direction === 'asc' ? valA - valB : valB - valA;
    });

    sorted.forEach(h => {
        const tr = document.createElement('tr');
        tr.innerHTML = `<td>${h.path}</td><td style="color:green">+${h.additions}</td><td style="color:red">-${h.deletions}</td><td>${h.commits}</td>`;
        tbody.appendChild(tr);
    });
}

function sortHotspots(column) {
    const cache = getProjectCache(currentProject);
    if (currentSort.column === column) {
        currentSort.direction = currentSort.direction === 'asc' ? 'desc' : 'asc';
    } else {
        currentSort.column = column;
        currentSort.direction = 'desc';
        if (column === 'path') currentSort.direction = 'asc';
    }
    renderHotspots();
}

async function loadHealth() {
    if (!currentProject) return;
    const cache = getProjectCache(currentProject);
    if (cache.health) {
        initHealthChart(cache.health);
        return;
    }
    try {
        cache.health = await window.go.main.App.GetHealth(currentProject);
        initHealthChart(cache.health);
    } catch (e) { console.error("Failed to load health data", e); }
}

function initHealthChart(data) {
    const chartDom = document.getElementById('health-chart');
    if (!healthChart) healthChart = echarts.init(chartDom);

    const scatterData = data.map(d => {
        return [
            d.line_count,
            d.complexity,
            d.commits,
            d.path
        ];
    });

    const maxCommits = Math.max(...data.map(d => d.commits), 1);

    const option = {
        title: {
            text: 'Complexity vs. File Size (Bubble Size = Churn)',
            left: 'center'
        },
        tooltip: {
            formatter: function (param) {
                const val = param.value;
                return `
                    <div style="font-weight:bold;margin-bottom:4px;max-width:300px;word-wrap:break-word;">${val[3]}</div>
                    Lines of Code: ${val[0]}<br/>
                    Complexity (;): ${val[1]}<br/>
                    Commits (Churn): ${val[2]}
                `;
            }
        },
        toolbox: {
            feature: {
                brush: {
                    type: ['rect', 'polygon', 'keep', 'clear']
                },
                dataZoom: {},
                restore: {}
            },
            right: 20
        },
        brush: {
            toolbox: ['rect', 'polygon', 'keep', 'clear'],
            xAxisIndex: 0,
            yAxisIndex: 0,
            outOfBrush: {
                colorAlpha: 0.1
            }
        },
        dataZoom: [
            { type: 'inside', xAxisIndex: 0 },
            { type: 'inside', yAxisIndex: 0 }
        ],
        xAxis: {
            name: 'Lines of Code',
            type: 'value',
            splitLine: { show: false }
        },
        yAxis: {
            name: 'Complexity',
            type: 'value',
            splitLine: { show: false }
        },
        visualMap: {
            type: 'continuous',
            dimension: 2,
            min: 0,
            max: maxCommits,
            inRange: {
                color: ['#ffeb3b', '#f44336', '#d32f2f']
            },
            show: false
        },
        series: [{
            type: 'scatter',
            data: scatterData,
            symbolSize: function (data) {
                const size = (data[2] / maxCommits) * 50;
                return Math.max(size, 5);
            },
            itemStyle: {
                opacity: 0.7,
                borderColor: '#333',
                borderWidth: 1
            }
        }]
    };
    healthChart.setOption(option);

    healthChart.on('brushEnd', function (params) {
        const area = params.areas[0];
        if (!area) return;
        
        const coordRange = area.coordRange;
        if (coordRange && coordRange[0] && coordRange[1]) {
            healthChart.dispatchAction({
                type: 'dataZoom',
                startValue: coordRange[0][0],
                endValue: coordRange[0][1],
                xAxisIndex: 0
            });
            healthChart.dispatchAction({
                type: 'dataZoom',
                startValue: coordRange[1][0],
                endValue: coordRange[1][1],
                yAxisIndex: 0
            });
        }
    });
}

async function loadActivity() {
    if (!currentProject) return;
    const cache = getProjectCache(currentProject);
    if (cache.activity) return cache.activity;
    
    try {
        cache.activity = await window.go.main.App.GetActivity(currentProject);
        return cache.activity;
    } catch (e) { console.error("Failed to load activity", e); }
}

function initMainChart() {
    const cache = getProjectCache(currentProject);
    const activityData = cache.activity;
    
    const chartDom = document.getElementById('activity-chart');
    if (!mainChart) {
        const cache = getProjectCache(currentProject);
        mainChart = echarts.init(chartDom);
        mainChart.on('dataZoom', debounce(() => {
            const zoom = mainChart.getOption().dataZoom[0];
            const startDate = cache.activity[Math.floor(zoom.startValue)]?.date;
            const endDate = cache.activity[Math.ceil(zoom.endValue)]?.date;
            
            if (document.getElementById('timeline-page').classList.contains('hidden') === false) {
                loadHotspots(startDate, endDate);
                loadStats(startDate, endDate);
            }
        }, 500));
    }
    const dates = activityData.map(d => d.date);
    const commits = activityData.map(d => d.commits);
    const additions = activityData.map(d => d.additions);
    const deletions = activityData.map(d => d.deletions);

    const option = {
        tooltip: { trigger: 'axis' },
        legend: { data: ['Commits', 'Additions', 'Deletions'] },
        grid: { left: '2%', right: '2%', bottom: '15%', top: '15%', containLabel: true },
        xAxis: { type: 'category', data: dates },
        yAxis: [{ type: 'value', name: 'Lines' }, { type: 'value', name: 'Commits' }],
        dataZoom: [
            {
                type: 'slider',
                show: true
            },
            {
                type: 'inside',
                zoomOnMouseWheel: false,
                moveOnMouseMove: false,
                moveOnMouseWheel: false
            }
        ],
        series: [
            { name: 'Additions', type: 'bar', stack: 'Lines', data: additions, itemStyle: { color: '#28a745' } },
            { name: 'Deletions', type: 'bar', stack: 'Lines', data: deletions, itemStyle: { color: '#dc3545' } },
            { name: 'Commits', type: 'line', yAxisIndex: 1, data: commits, itemStyle: { color: '#6200ee' }, smooth: true }
        ]
    };

    mainChart.setOption(option);
}

function initHeatmap() {
    const cache = getProjectCache(currentProject);
    const activityData = cache.activity;
    
    const chartDom = document.getElementById('heatmap-chart');
    if (!heatmapChart) heatmapChart = echarts.init(chartDom);
    const heatmapData = activityData.map(d => [d.date, d.commits]);
    
    const project = projects.find(p => p.id == currentProject);
    const yearsSet = new Set(activityData.map(d => d.date.split('-')[0]));
    
    if (project) {
        if (project.since) yearsSet.add(project.since.split('-')[0]);
        if (project.end) yearsSet.add(project.end.split('-')[0]);
        else yearsSet.add(new Date().toISOString().split('T')[0].split('-')[0]);
    }
    
    const years = [...yearsSet].sort();
    const calendars = [];
    const series = [];
    years.forEach((year, index) => {
        calendars.push({ 
            top: 50 + (index * 150),
            left: 30, 
            right: 10, 
            range: year, 
            cellSize: ['auto', 12],
            yearLabel: { show: true, position: 'top', margin: 10, fontSize: 16 }
        });
        series.push({ type: 'heatmap', coordinateSystem: 'calendar', calendarIndex: index, data: heatmapData });
    });
    chartDom.style.height = (years.length * 150 + 70) + 'px';
    heatmapChart.resize();
    heatmapChart.setOption({
        tooltip: {
            position: 'top',
            formatter: function (p) {
                const date = p.value[0];
                const commits = p.value[1];
                return `<div style="font-weight:bold;margin-bottom:4px;">${date}</div>Commits: ${commits}`;
            }
        },
        visualMap: { min: 0, max: Math.max(...activityData.map(d => d.commits), 1), type: 'piecewise', orient: 'horizontal', left: 'center', top: 0, padding: 0, itemGap: 5, textGap: 5 },
        calendar: calendars,
        series: series
    }, true);
}

async function loadTreemap() {
    if (!currentProject) return;
    const cache = getProjectCache(currentProject);
    if (cache.treemap) {
        initTreemap(cache.treemap);
        return;
    }
    try {
        cache.treemap = await window.go.main.App.GetTreemap(currentProject);
        initTreemap(cache.treemap);
    } catch (e) { console.error("Failed to load treemap", e); }
}

function initTreemap(data) {
    const chartDom = document.getElementById('treemap-chart');
    if (!treemapChart) treemapChart = echarts.init(chartDom);

    const formatNum = (num) => {
        if (num >= 1000000) return (num / 1000000).toFixed(1) + 'M';
        if (num >= 1000) return (num / 1000).toFixed(1) + 'k';
        return num;
    };

    const option = {
        title: { text: 'Code Volume & Churn', left: 'center' },
        tooltip: {
            formatter: (info) => {
                const value = info.value;
                if (!value) return info.name;
                return [
                    '<div class="tooltip-title" style="font-weight:bold;margin-bottom:4px;">' + echarts.format.encodeHTML(info.name) + '</div>',
                    'Lines of Code: ' + value[0],
                    'Commits: ' + value[1],
                    '<span style="color:#28a745;">Additions: +' + value[2] + '</span>',
                    '<span style="color:#dc3545;">Deletions: -' + value[3] + '</span>'
                ].join('<br>');
            }
        },
        series: [{
            type: 'treemap',
            data: data.children,
            leafDepth: 1,
            visualDimension: 1,
            visualMin: 0,
            colorMappingBy: 'value',
            color: ['#4a90e2', '#3023ae', '#0f0c29'],
            label: {
                show: true,
                formatter: (info) => {
                    const v = info.value;
                    if (!v) return info.name;
                    return [
                        info.name,
                        `LoC: ${formatNum(v[0])}`,
                        `Commits: ${formatNum(v[1])}`,
                        `Churn: +${formatNum(v[2])}/-${formatNum(v[3])}`
                    ].join('\n');
                },
                lineHeight: 16
            },
            emphasis: {
                itemStyle: {
                    color: '#ff9800',
                    borderWidth: 2,
                    borderColor: '#fff'
                }
            },
            levels: [
                { 
                    itemStyle: { borderColor: '#555', borderWidth: 4, gapWidth: 4 }
                },
                { 
                    colorSaturation: [0.35, 0.8],
                    itemStyle: { borderColor: '#aaa', borderWidth: 2, gapWidth: 2 } 
                },
                { 
                    colorSaturation: [0.35, 0.8],
                    itemStyle: { borderColor: '#ccc', borderWidth: 1, gapWidth: 1 } 
                }
            ]
        }]
    };
    treemapChart.setOption(option);
}

async function runQuery() {
    const query = document.getElementById('query-input').value.trim();
    const errorDiv = document.getElementById('query-error');
    const table = document.getElementById('query-table');
    
    errorDiv.textContent = '';
    table.querySelector('thead').innerHTML = '';
    table.querySelector('tbody').innerHTML = '';
    
    if (!query) {
        errorDiv.textContent = 'Please enter a query';
        return;
    }

    if (!currentProject) {
        errorDiv.textContent = 'Please select a project first';
        return;
    }

    try {
        const data = await window.go.main.App.RunQuery(currentProject, query);
        
        if (data.error) {
            errorDiv.textContent = data.error;
            return;
        }
        
        if (data.columns && data.rows) {
            const thead = table.querySelector('thead');
            const headerRow = document.createElement('tr');
            data.columns.forEach(col => {
                const th = document.createElement('th');
                th.textContent = col;
                th.style.border = '1px solid #ddd';
                th.style.padding = '8px';
                th.style.background = '#f5f5f5';
                th.style.color = '#333';
                th.style.textAlign = 'left';
                headerRow.appendChild(th);
            });
            thead.appendChild(headerRow);
            
            const tbody = table.querySelector('tbody');
            data.rows.forEach(row => {
                const tr = document.createElement('tr');
                data.columns.forEach(col => {
                    const td = document.createElement('td');
                    let val = row[col];
                    if (val === null) val = 'NULL';
                    else if (typeof val === 'object') val = JSON.stringify(val);
                    td.textContent = val;
                    td.style.border = '1px solid #ddd';
                    td.style.padding = '8px';
                    td.style.maxWidth = '300px';
                    td.style.overflow = 'hidden';
                    td.style.textOverflow = 'ellipsis';
                    td.style.whiteSpace = 'nowrap';
                    tr.appendChild(td);
                });
                tbody.appendChild(tr);
            });
        }
    } catch (e) {
        errorDiv.textContent = 'Error: ' + e.message;
    }
}

function clearQuery() {
    document.getElementById('query-input').value = '';
    document.getElementById('query-error').textContent = '';
    document.getElementById('query-table').querySelector('thead').innerHTML = '';
    document.getElementById('query-table').querySelector('tbody').innerHTML = '';
}

document.addEventListener('DOMContentLoaded', () => {
    loadProjects();
    window.addEventListener('resize', () => {
        [mainChart, heatmapChart, treemapChart, healthChart].forEach(c => c && c.resize());
    });
    
    document.getElementById('query-input').addEventListener('keydown', (e) => {
        if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
            e.preventDefault();
            runQuery();
        }
    });
    
    if (window.runtime && window.runtime.EventsOn) {
        window.runtime.EventsOn('analysis-progress', (progress) => {
            if (isAnalyzing) {
                document.getElementById('progress-bar').style.width = progress.percent + '%';
                document.getElementById('progress-message').textContent = progress.message || 'Analyzing...';
            }
        });
    }
});
