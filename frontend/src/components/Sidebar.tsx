import React, { useMemo, useState } from 'react';
import type { Lesson, Prof, Session } from '../types';
import {
  Archive,
  BookOpen,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  FileText,
  FolderOpen,
  Play,
  Search,
} from 'lucide-react';

interface SidebarProps {
  sessions: Session[];
  activeSessionId: string;
  busyBySession: Record<string, boolean>;
  profs: Prof[];
  lessons: Lesson[];
  onSelectSession: (id: string) => void;
  onArchiveSession: (id: string, archived: boolean) => void;
  onReviewLesson: (lesson: Lesson) => void;
  onResumeLesson: (lesson: Lesson) => void;
  onOpenFolder: () => void;
  onOpenIndex: () => void;
}

function relativeAge(iso: string): string {
  const diffMs = Date.now() - new Date(iso).getTime();
  const mins = Math.floor(diffMs / 60000);
  if (mins < 60) return `${Math.max(1, mins)}m`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h`;
  return `${Math.floor(hrs / 24)}d`;
}

export const Sidebar: React.FC<SidebarProps> = ({
  sessions,
  activeSessionId,
  busyBySession,
  profs,
  lessons,
  onSelectSession,
  onArchiveSession,
  onReviewLesson,
  onResumeLesson,
  onOpenFolder,
  onOpenIndex,
}) => {
  const [showArchived, setShowArchived] = useState(false);
  const [filter, setFilter] = useState('');

  const activeSessions = sessions.filter((s) => !s.archived);
  const archivedSessions = sessions.filter((s) => s.archived);

  const dueLessons = useMemo(() => lessons.filter((l) => l.due), [lessons]);

  const filteredLessons = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return lessons;
    return lessons.filter(
      (l) =>
        l.title.toLowerCase().includes(q) ||
        l.tags.some((t) => t.toLowerCase().includes(q)),
    );
  }, [lessons, filter]);

  const profBadge = (profId: string) => {
    const p = profs.find((x) => x.id === profId);
    return p ? { name: p.name, accent: p.accent } : { name: 'Dev', accent: '#d97706' };
  };

  return (
    <aside
      className="w-64 shrink-0 border-r flex flex-col h-full overflow-hidden text-xs"
      style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
    >
      <div className="p-3 overflow-y-auto flex-1 space-y-4">
        <div>
          <div className="font-semibold uppercase tracking-wider text-[10px] mb-1.5" style={{ color: 'var(--text-muted)' }}>
            Sessions
          </div>
          <div className="space-y-0.5">
            {activeSessions.map((s) => {
              const badge = profBadge(s.profId);
              const isActive = s.id === activeSessionId;
              const isThinking = !!busyBySession[s.id];
              return (
                <div
                  key={s.id}
                  onClick={() => onSelectSession(s.id)}
                  className="group flex items-center justify-between px-2 py-1.5 rounded-md cursor-pointer"
                  style={{
                    background: isActive ? 'var(--bg-muted)' : 'transparent',
                    fontWeight: isActive ? 600 : 400,
                  }}
                >
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      className={`w-2 h-2 rounded-full shrink-0 ${isThinking ? 'animate-pulse' : ''}`}
                      style={{ background: isThinking ? '#f59e0b' : badge.accent }}
                      title={isThinking ? `${badge.name} (thinking...)` : badge.name}
                    />
                    <span className="truncate">{s.title}</span>
                  </div>
                  <div className="flex items-center gap-1 shrink-0">
                    <span className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                      {relativeAge(s.updatedAt)}
                    </span>
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onArchiveSession(s.id, true);
                      }}
                      className="opacity-0 group-hover:opacity-75 hover:opacity-100 p-0.5"
                      title="Archive session"
                    >
                      <Archive size={11} />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>

          {archivedSessions.length > 0 && (
            <div className="mt-2">
              <button
                type="button"
                onClick={() => setShowArchived(!showArchived)}
                className="flex items-center gap-1 text-[11px] py-1"
                style={{ color: 'var(--text-muted)' }}
              >
                {showArchived ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                Archived ({archivedSessions.length})
              </button>
              {showArchived && (
                <div className="space-y-0.5 pl-2">
                  {archivedSessions.map((s) => (
                    <div
                      key={s.id}
                      onClick={() => onSelectSession(s.id)}
                      className="flex items-center justify-between px-2 py-1 rounded cursor-pointer opacity-75 hover:opacity-100"
                    >
                      <span className="truncate">{s.title}</span>
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          onArchiveSession(s.id, false);
                        }}
                        className="text-[10px] underline"
                      >
                        Restore
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {dueLessons.length > 0 && (
          <div>
            <div className="flex items-center justify-between mb-1.5">
              <span className="font-semibold uppercase tracking-wider text-[10px] flex items-center gap-1" style={{ color: '#f59e0b' }}>
                <CalendarClock size={11} /> Due for review
              </span>
              <span
                className="px-1.5 py-0.2 rounded-full text-[10px] font-semibold"
                style={{ background: 'rgba(217, 119, 6, 0.2)', color: '#f59e0b' }}
              >
                {dueLessons.length}
              </span>
            </div>
            <div className="space-y-1">
              {dueLessons.map((l) => (
                <div
                  key={`due-${l.slug}`}
                  onClick={() => onReviewLesson(l)}
                  className="p-2 rounded-md border cursor-pointer hover:opacity-90 flex items-center justify-between gap-2"
                  style={{ background: 'var(--bg-card)', borderColor: '#d97706' }}
                  title="Click to start spaced-repetition quiz"
                >
                  <span className="font-medium truncate">{l.title}</span>
                  <span className="text-[10px] shrink-0" style={{ color: '#f59e0b' }}>
                    Quiz
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}

        <div>
          <div className="font-semibold uppercase tracking-wider text-[10px] mb-1.5" style={{ color: 'var(--text-muted)' }}>
            Lessons ({lessons.length})
          </div>
          <div
            className="flex items-center gap-1.5 px-2 py-1 rounded-md border mb-2"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <Search size={12} style={{ color: 'var(--text-muted)' }} />
            <input
              type="text"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Filter by title or tag..."
              className="bg-transparent outline-none w-full text-xs"
            />
          </div>

          <div className="space-y-1">
            {filteredLessons.length === 0 ? (
              <p className="text-[11px] italic" style={{ color: 'var(--text-muted)' }}>
                No saved lessons yet.
              </p>
            ) : (
              filteredLessons.map((l) => (
                <div
                  key={l.slug}
                  onClick={() => onReviewLesson(l)}
                  className="group p-2 rounded-md border cursor-pointer hover:opacity-90"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                  title="Click to quiz · or Resume to continue studying"
                >
                  <div className="flex items-center justify-between gap-1">
                    <span className="font-medium truncate flex items-center gap-1">
                      <BookOpen size={11} />
                      {l.title}
                    </span>
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onResumeLesson(l);
                      }}
                      className="opacity-70 hover:opacity-100 px-1.5 py-0.5 rounded border text-[9px] flex items-center gap-0.5 shrink-0"
                      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-muted)' }}
                      title="Resume lesson in a new tab"
                    >
                      <Play size={8} /> Resume
                    </button>
                  </div>
                  <div className="flex items-center justify-between gap-1 mt-0.5 text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    <span className="truncate">
                      {l.tags.length > 0 ? l.tags.map((t) => `#${t}`).join(' ') : l.created}
                    </span>
                    {l.nextReview && (
                      <span className="shrink-0" style={{ color: l.due ? '#f59e0b' : 'var(--text-muted)' }}>
                        rev {l.nextReview}
                      </span>
                    )}
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      </div>

      <div className="p-2.5 border-t flex gap-1.5" style={{ borderColor: 'var(--border-main)' }}>
        <button
          type="button"
          onClick={onOpenIndex}
          className="flex-1 flex items-center justify-center gap-1 py-1.5 px-2 rounded border text-[11px] font-medium hover:opacity-80"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <FileText size={12} /> INDEX.md
        </button>
        <button
          type="button"
          onClick={onOpenFolder}
          className="flex-1 flex items-center justify-center gap-1 py-1.5 px-2 rounded border text-[11px] font-medium hover:opacity-80"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
        >
          <FolderOpen size={12} /> Folder
        </button>
      </div>
    </aside>
  );
};
