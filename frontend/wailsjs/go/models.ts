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
	export class AskResponse {
	    session: store.Session;
	    forked: boolean;
	    parentSession?: store.Session;
	    savedLesson?: store.Lesson;
	    tokensUsed: number;
	    durationSec: number;
	
	    static createFrom(source: any = {}) {
	        return new AskResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session = this.convertValues(source["session"], store.Session);
	        this.forked = source["forked"];
	        this.parentSession = this.convertValues(source["parentSession"], store.Session);
	        this.savedLesson = this.convertValues(source["savedLesson"], store.Lesson);
	        this.tokensUsed = source["tokensUsed"];
	        this.durationSec = source["durationSec"];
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
	
	export class Lesson {
	    slug: string;
	    title: string;
	    tags: string[];
	    created: string;
	    summary: string;
	    nextReview?: string;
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
	        this.filePath = source["filePath"];
	    }
	}
	export class ReviewResult {
	    score: number;
	    of: number;
	
	    static createFrom(source: any = {}) {
	        return new ReviewResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.score = source["score"];
	        this.of = source["of"];
	    }
	}
	export class Message {
	    id: string;
	    role: string;
	    content: string;
	    corrections?: string[];
	    review?: ReviewResult;
	    timestamp: string;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.role = source["role"];
	        this.content = source["content"];
	        this.corrections = source["corrections"];
	        this.review = this.convertValues(source["review"], ReviewResult);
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
	
	export class Session {
	    id: string;
	    title: string;
	    profId: string;
	    conversationId?: string;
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
	        this.conversationId = source["conversationId"];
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
	    model: string;
	    effort: string;
	    autoFork: boolean;
	    defaultProfId: string;
	    lessonsDir: string;
	    dockSide: string;
	    fontScale: number;
	    replyLength: number;
	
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
	        this.model = source["model"];
	        this.effort = source["effort"];
	        this.autoFork = source["autoFork"];
	        this.defaultProfId = source["defaultProfId"];
	        this.lessonsDir = source["lessonsDir"];
	        this.dockSide = source["dockSide"];
	        this.fontScale = source["fontScale"];
	        this.replyLength = source["replyLength"];
	    }
	}

}

