export type ThemeMode = 'light' | 'dark' | 'black';

export interface Prof {
  id: string;
  name: string;
  title: string;
  accent: string;
  description: string;
  keywords: string[];
  systemHint: string;
}

export interface ReviewResult {
  score: number;
  of: number;
}

export interface Message {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  corrections?: string[];
  review?: ReviewResult;
  timestamp: string;
}

export interface Session {
  id: string;
  title: string;
  profId: string;
  conversationId?: string;
  tags?: string[];
  archived: boolean;
  createdAt: string;
  updatedAt: string;
  messages: Message[];
}

export interface Lesson {
  slug: string;
  title: string;
  tags: string[];
  created: string;
  summary: string;
  nextReview?: string;
  filePath: string;
}

export interface Settings {
  theme: ThemeMode;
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
  dockSide: 'left' | 'right';
  fontScale: number;
  replyLength: number;
}

export interface ModelInfo {
  id: string;
  name: string;
}

export interface AskRequest {
  sessionId: string;
  prompt: string;
  mode: string;
  profId: string;
  model: string;
  replyLength?: number;
}

export interface AskResponse {
  session: Session;
  forked: boolean;
  parentSession?: Session;
  savedLesson?: Lesson;
  tokensUsed: number;
  durationSec: number;
}
