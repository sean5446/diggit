export namespace db {
	
	export class Project {
	    id: number;
	    name: string;
	    path: string;
	    since?: string;
	    end?: string;
	    last_scanned?: number;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.since = source["since"];
	        this.end = source["end"];
	        this.last_scanned = source["last_scanned"];
	    }
	}

}

export namespace main {
	
	export class Activity {
	    date: string;
	    commits: number;
	    additions: number;
	    deletions: number;
	
	    static createFrom(source: any = {}) {
	        return new Activity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.commits = source["commits"];
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	    }
	}
	export class AnalysisProgress {
	    status: string;
	    percent: number;
	    message: string;
	    commits: number;
	    files: number;
	    total_commits: number;
	
	    static createFrom(source: any = {}) {
	        return new AnalysisProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.percent = source["percent"];
	        this.message = source["message"];
	        this.commits = source["commits"];
	        this.files = source["files"];
	        this.total_commits = source["total_commits"];
	    }
	}
	export class HealthNode {
	    path: string;
	    line_count: number;
	    complexity: number;
	    commits: number;
	
	    static createFrom(source: any = {}) {
	        return new HealthNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.line_count = source["line_count"];
	        this.complexity = source["complexity"];
	        this.commits = source["commits"];
	    }
	}
	export class Hotspot {
	    path: string;
	    additions: number;
	    deletions: number;
	    commits: number;
	
	    static createFrom(source: any = {}) {
	        return new Hotspot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	        this.commits = source["commits"];
	    }
	}
	export class TreemapNode {
	    name: string;
	    children?: TreemapNode[];
	    value?: number[];
	
	    static createFrom(source: any = {}) {
	        return new TreemapNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.children = this.convertValues(source["children"], TreemapNode);
	        this.value = source["value"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

