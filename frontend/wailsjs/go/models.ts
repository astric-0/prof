export namespace ai {
	
	export class ModelInfo {
	    id: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}

}

export namespace main {
	
	export class AgentInfo {
	    id: string;
	    name: string;
	    description?: string;
	    command: string;
	    args: string[];
	    available: boolean;
	    resolvedPath?: string;
	    supportsEffort: boolean;
	    presets?: store.AgentModel[];
	
	    static createFrom(source: any = {}) {
	        return new AgentInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.available = source["available"];
	        this.resolvedPath = source["resolvedPath"];
	        this.supportsEffort = source["supportsEffort"];
	        this.presets = this.convertValues(source["presets"], store.AgentModel);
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
	export class AskAck {
	    sessionId: string;
	    userId: string;
	    assistantId: string;
	    session: store.Session;
	
	    static createFrom(source: any = {}) {
	        return new AskAck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.userId = source["userId"];
	        this.assistantId = source["assistantId"];
	        this.session = this.convertValues(source["session"], store.Session);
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
	export class AskRequest {
	    sessionId: string;
	    prompt: string;
	    mode: string;
	    profId: string;
	    model: string;
	    replyLength?: number;
	
	    static createFrom(source: any = {}) {
	        return new AskRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.prompt = source["prompt"];
	        this.mode = source["mode"];
	        this.profId = source["profId"];
	        this.model = source["model"];
	        this.replyLength = source["replyLength"];
	    }
	}
	export class UndoForkResult {
	    parentSession: store.Session;
	    forkSession: store.Session;
	
	    static createFrom(source: any = {}) {
	        return new UndoForkResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.parentSession = this.convertValues(source["parentSession"], store.Session);
	        this.forkSession = this.convertValues(source["forkSession"], store.Session);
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

export namespace store {
	
	export class AgentModel {
	    id: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentModel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class GradeRecord {
	    date: string;
	    quality: string;
	    score?: number;
	    of?: number;
	    source?: string;
	    stepBefore?: number;
	
	    static createFrom(source: any = {}) {
	        return new GradeRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.quality = source["quality"];
	        this.score = source["score"];
	        this.of = source["of"];
	        this.source = source["source"];
	        this.stepBefore = source["stepBefore"];
	    }
	}
	export class Lesson {
	    slug: string;
	    title: string;
	    tags: string[];
	    created: string;
	    summary: string;
	    nextReview?: string;
	    due: boolean;
	    filePath: string;
	
	    static createFrom(source: any = {}) {
	        return new Lesson(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slug = source["slug"];
	        this.title = source["title"];
	        this.tags = source["tags"];
	        this.created = source["created"];
	        this.summary = source["summary"];
	        this.nextReview = source["nextReview"];
	        this.due = source["due"];
	        this.filePath = source["filePath"];
	    }
	}
	export class ReviewResult {
	    score: number;
	    of: number;
	    quality?: string;
	
	    static createFrom(source: any = {}) {
	        return new ReviewResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.score = source["score"];
	        this.of = source["of"];
	        this.quality = source["quality"];
	    }
	}
	export class ToolChip {
	    id: string;
	    title: string;
	    kind: string;
	    status: string;
	    verdict?: string;
	
	    static createFrom(source: any = {}) {
	        return new ToolChip(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.verdict = source["verdict"];
	    }
	}
	export class Message {
	    id: string;
	    role: string;
	    content: string;
	    thought?: string;
	    corrections?: string[];
	    tools?: ToolChip[];
	    review?: ReviewResult;
	    error?: string;
	    forkId?: string;
	    timestamp: string;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.role = source["role"];
	        this.content = source["content"];
	        this.thought = source["thought"];
	        this.corrections = source["corrections"];
	        this.tools = this.convertValues(source["tools"], ToolChip);
	        this.review = this.convertValues(source["review"], ReviewResult);
	        this.error = source["error"];
	        this.forkId = source["forkId"];
	        this.timestamp = source["timestamp"];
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
	export class Prof {
	    id: string;
	    name: string;
	    title: string;
	    accent: string;
	    description: string;
	    keywords: string[];
	    systemHint: string;
	
	    static createFrom(source: any = {}) {
	        return new Prof(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.title = source["title"];
	        this.accent = source["accent"];
	        this.description = source["description"];
	        this.keywords = source["keywords"];
	        this.systemHint = source["systemHint"];
	    }
	}
	export class Review {
	    step: number;
	    next: string;
	    history: GradeRecord[];
	
	    static createFrom(source: any = {}) {
	        return new Review(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.step = source["step"];
	        this.next = source["next"];
	        this.history = this.convertValues(source["history"], GradeRecord);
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
	
	export class Session {
	    id: string;
	    title: string;
	    profId: string;
	    agentId?: string;
	    conversationId?: string;
	    seed?: string;
	    primed: boolean;
	    routeFrom?: string;
	    lessonSlug?: string;
	    tags?: string[];
	    archived: boolean;
	    createdAt: string;
	    updatedAt: string;
	    messages: Message[];
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.profId = source["profId"];
	        this.agentId = source["agentId"];
	        this.conversationId = source["conversationId"];
	        this.seed = source["seed"];
	        this.primed = source["primed"];
	        this.routeFrom = source["routeFrom"];
	        this.lessonSlug = source["lessonSlug"];
	        this.tags = source["tags"];
	        this.archived = source["archived"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.messages = this.convertValues(source["messages"], Message);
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
	export class Settings {
	    theme: string;
	    ghostMode: boolean;
	    ghostOpacity: number;
	    activeOpacity: number;
	    fadeDelayMs: number;
	    showVisibilityBar: boolean;
	    alwaysOnTop: boolean;
	    agent: string;
	    model: string;
	    agentModels?: Record<string, string>;
	    effort: string;
	    autoFork: boolean;
	    defaultProfId: string;
	    lessonsDir: string;
	    dockSide: string;
	    fontScale: number;
	    replyLength: number;
	    hotkey: string;
	    launchHotkey: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.ghostMode = source["ghostMode"];
	        this.ghostOpacity = source["ghostOpacity"];
	        this.activeOpacity = source["activeOpacity"];
	        this.fadeDelayMs = source["fadeDelayMs"];
	        this.showVisibilityBar = source["showVisibilityBar"];
	        this.alwaysOnTop = source["alwaysOnTop"];
	        this.agent = source["agent"];
	        this.model = source["model"];
	        this.agentModels = source["agentModels"];
	        this.effort = source["effort"];
	        this.autoFork = source["autoFork"];
	        this.defaultProfId = source["defaultProfId"];
	        this.lessonsDir = source["lessonsDir"];
	        this.dockSide = source["dockSide"];
	        this.fontScale = source["fontScale"];
	        this.replyLength = source["replyLength"];
	        this.hotkey = source["hotkey"];
	        this.launchHotkey = source["launchHotkey"];
	    }
	}

}

export namespace window {
	
	export class HotkeyStatus {
	    hotkey: string;
	    active: boolean;
	    mode: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new HotkeyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hotkey = source["hotkey"];
	        this.active = source["active"];
	        this.mode = source["mode"];
	        this.error = source["error"];
	    }
	}

}

