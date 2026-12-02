/**
 * Sanitizes half-written [prof-app] protocol markers during live streaming
 * so raw HTML comments, open correction fences, and raw lesson dumps don't flicker.
 * Authoritative parsing still happens once in Go on turn completion.
 */
export function sanitizeStreamingDisplay(raw: string, streaming: boolean): {
  display: string;
  writingLesson: boolean;
  corrections: string[];
} {
  let text = raw.replace(/\r\n/g, '\n');

  // 1. If the reply starts with an unclosed HTML comment (meta line arriving), hide it.
  if (/^\s*<!--/.test(text) && !text.includes('-->')) {
    return { display: '', writingLesson: false, corrections: [] };
  }

  // 2. Strip complete <!--prof {...}--> and <!--prof-review {...}--> comments.
  text = text.replace(/^\s*<!--\s*prof\s+\{[\s\S]*?\}\s*-->\s*\n?/m, '');
  text = text.replace(/<!--\s*prof-review\s+\{[\s\S]*?\}\s*-->/g, '');

  // 3. Extract closed ```correction blocks, and hide any unclosed trailing ```correction fence.
  const corrections: string[] = [];
  text = text.replace(/```correction\s*\n([\s\S]*?)```\s*\n?/g, (_m, inner: string) => {
    for (const line of inner.trim().split('\n')) {
      const trimmed = line.trim();
      if (trimmed) corrections.push(trimmed);
    }
    return '';
  });

  const openCorrIdx = text.indexOf('```correction');
  if (openCorrIdx >= 0) {
    text = text.slice(0, openCorrIdx);
  }

  // 4. Handle <<<LESSON ... LESSON>>> (complete or still streaming).
  let writingLesson = false;
  if (/<<<LESSON[\s\S]*?LESSON>>>/.test(text)) {
    text = text.replace(/<<<LESSON[\s\S]*?LESSON>>>/g, '');
  } else {
    const lessonStart = text.indexOf('<<<LESSON');
    if (lessonStart >= 0) {
      writingLesson = true;
      text = text.slice(0, lessonStart).trimEnd();
    }
  }

  // 5. While streaming, hold back trailing partial marker prefixes (<, <!, <<, <<<...).
  if (streaming) {
    text = text.replace(/(?:<<<?L?E?S?S?O?N?|<!--?p?r?o?f?|```c?o?r?r?e?c?t?i?o?n?)$/, '');
  }

  return {
    display: text.trim(),
    writingLesson,
    corrections,
  };
}
