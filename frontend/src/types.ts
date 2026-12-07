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
  quality?: 'again' | 'good' | 'easy';
}

export interface ToolChip {
  id: string;
  title: string;
  kind: string;
  status: string;
  verdict?: string;
}

export interface Message {
  id: string;
  role: 'user' | 'assistant' | 'note';
  content: string;
  thought?: string;
  corrections?: string[];
  tools?: ToolChip[];
  review?: ReviewResult;
  error?: string;
  forkId?: string;
  timestamp: string;
}

export interface Session {
  id: string;
  title: string;
  profId: string;
  agentId?: string;
  conversationId?: string;
  seed?: string;
  primed?: boolean;
  routeFrom?: string;
  lessonSlug?: string;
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
  due: boolean;
  filePath: string;
}

export interface Review {
  step: number;
  next: string;
  history: { date: string; quality: string; score?: number; of?: number }[];
}

export interface Settings {
  theme: ThemeMode;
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
  dockSide: 'left' | 'right';
  fontScale: number;
  replyLength: number;
  hotkey: string;
  launchHotkey: string;
}

export interface ModelInfo {
  id: string;
  name: string;
}

export interface AgentInfo {
  id: string;
  name: string;
  description?: string;
  command: string;
  args: string[];
  available: boolean;
  resolvedPath?: string;
  supportsEffort: boolean;
  presets?: ModelInfo[];
}

export interface AskRequest {
  sessionId: string;
  prompt: string;
  mode: string;
  profId: string;
  model: string;
  replyLength?: number;
}

export interface AskAck {
  sessionId: string;
  userId: string;
  assistantId: string;
  session: Session;
}

export interface UndoForkResult {
  parentSession: Session;
  forkSession: Session;
}

export interface StreamEventPayload {
  sessionId: string;
  messageId: string;
  kind: 'chunk' | 'thought' | 'tool' | 'usage';
  text?: string;
  tool?: ToolChip;
  tokensUsed?: number;
  contextSize?: number;
}

export interface TurnDonePayload {
  sessionId: string;
  session: Session;
  forked: boolean;
  parentSession?: Session;
  savedLesson?: Lesson;
  tokensUsed: number;
  durationSec: number;
  engineMode?: 'acp' | 'one-shot' | string;
  agentId?: string;
  agentName?: string;
  warning?: string;
  error?: string;
  stopped?: boolean;
}
