import React, { useEffect, useMemo, useRef, useState } from 'react';
import DOMPurify from 'dompurify';
import { marked } from 'marked';
import mermaid from 'mermaid';
import hljs from 'highlight.js';
import 'highlight.js/styles/github-dark.css';
import { Maximize2, X } from 'lucide-react';

interface MarkdownViewProps {
  content: string;
  dark: boolean;
}

interface Segment {
  type: 'markdown' | 'mermaid';
  text: string;
}

function splitMermaid(raw: string): Segment[] {
  const regex = /```mermaid\s*\r?\n([\s\S]*?)```/g;
  const parts: Segment[] = [];
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = regex.exec(raw)) !== null) {
    if (m.index > last) {
      parts.push({ type: 'markdown', text: raw.slice(last, m.index) });
    }
    parts.push({ type: 'mermaid', text: m[1].trim() });
    last = regex.lastIndex;
  }
  if (last < raw.length) {
    parts.push({ type: 'markdown', text: raw.slice(last) });
  }
  return parts;
}

const MermaidBlock: React.FC<{ code: string; dark: boolean }> = ({ code, dark }) => {
  const [svg, setSvg] = useState<string>('');
  const [err, setErr] = useState<string>('');
  const [zoomed, setZoomed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    mermaid.initialize({
      startOnLoad: false,
      theme: dark ? 'dark' : 'neutral',
      securityLevel: 'strict',
      htmlLabels: false,
    });
    const id = 'mmd-' + Math.random().toString(36).slice(2, 10);
    mermaid
      .render(id, code)
      .then((res) => {
        if (!cancelled) {
          const cleanSvg = DOMPurify.sanitize(res.svg, {
            USE_PROFILES: { svg: true, svgFilters: true },
          });
          setSvg(cleanSvg);
          setErr('');
        }
      })
      .catch((e) => {
        if (!cancelled) setErr(String(e));
      });
    return () => {
      cancelled = true;
    };
  }, [code, dark]);

  if (err) {
    return (
      <pre className="text-xs text-red-400">
        {code}
      </pre>
    );
  }

  return (
    <>
      <div
        className="relative my-2 rounded-lg border p-2 overflow-x-auto cursor-pointer group"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
        onClick={() => setZoomed(true)}
        title="Click to zoom diagram"
      >
        <button
          type="button"
          className="absolute top-1.5 right-1.5 opacity-60 group-hover:opacity-100 p-1 rounded"
          style={{ background: 'var(--bg-muted)' }}
          aria-label="Zoom diagram"
        >
          <Maximize2 size={13} />
        </button>
        <div
          className="flex justify-center [&>svg]:max-w-full [&>svg]:h-auto"
          dangerouslySetInnerHTML={{ __html: svg }}
        />
      </div>

      {zoomed && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
          onClick={() => setZoomed(false)}
        >
          <div
            className="relative max-w-[92vw] max-h-[88vh] overflow-auto rounded-xl p-6 shadow-2xl"
            style={{ background: 'var(--bg-card)' }}
            onClick={(e) => e.stopPropagation()}
          >
            <button
              type="button"
              onClick={() => setZoomed(false)}
              className="absolute top-3 right-3 p-1.5 rounded-lg"
              style={{ background: 'var(--bg-muted)' }}
            >
              <X size={16} />
            </button>
            <div
              className="[&>svg]:min-w-[480px] [&>svg]:h-auto"
              dangerouslySetInnerHTML={{ __html: svg }}
            />
          </div>
        </div>
      )}
    </>
  );
};

const HtmlMarkdown: React.FC<{ text: string }> = ({ text }) => {
  const ref = useRef<HTMLDivElement>(null);
  const html = useMemo(() => {
    const rawHtml = marked.parse(text, { async: false }) as string;
    return DOMPurify.sanitize(rawHtml);
  }, [text]);

  useEffect(() => {
    if (!ref.current) return;
    ref.current.querySelectorAll('pre code').forEach((block) => {
      hljs.highlightElement(block as HTMLElement);
    });
  }, [html]);

  return <div ref={ref} className="prof-md" dangerouslySetInnerHTML={{ __html: html }} />;
};

export const MarkdownView: React.FC<MarkdownViewProps> = ({ content, dark }) => {
  const segments = useMemo(() => splitMermaid(content), [content]);

  return (
    <div>
      {segments.map((seg, i) =>
        seg.type === 'mermaid' ? (
          <MermaidBlock key={i} code={seg.text} dark={dark} />
        ) : (
          <HtmlMarkdown key={i} text={seg.text} />
        ),
      )}
    </div>
  );
};
