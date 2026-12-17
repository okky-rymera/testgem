// This file has no imports, so a browser test with no page (e2e/tests/12-placeholders.spec.ts) can test it.

/** A {name} placeholder of test data. placeholders() of helpers.ts and the text parts of a step (TextChips, textParts) use it. */
export const placeholderPattern = /\{[a-z][a-z0-9_]*\}/

/** A [[name]] mention of a definition. */
export const mentionPattern = /\[\[[^[\]\n]{1,300}\]\]/

// A mention starts before a {x} inside it, so the {x} stays part of the mention.
const partSplit = new RegExp(`${mentionPattern.source}|${placeholderPattern.source}`, 'g')

/** A part of a text: plain text, a [[name]] mention or a {name} placeholder, and where it starts in the text. */
export type TextPart = { kind: 'text' | 'mention' | 'param'; text: string; start: number }

/** The text in parts, in order. The parts together are the whole text. */
export function textParts(text: string): TextPart[] {
  const out: TextPart[] = []
  let at = 0
  for (const m of text.matchAll(partSplit)) {
    if (m.index > at) out.push({ kind: 'text', text: text.slice(at, m.index), start: at })
    out.push({ kind: m[0].startsWith('[[') ? 'mention' : 'param', text: m[0], start: m.index })
    at = m.index + m[0].length
  }
  if (at < text.length) out.push({ kind: 'text', text: text.slice(at), start: at })
  return out
}

/** If the text has a part to colour: a mention (when mentions is true) or a placeholder (when params is true). */
export function hasColorParts(text: string, mentions: boolean, params: boolean) {
  return textParts(text).some((p) => (p.kind === 'mention' && mentions) || (p.kind === 'param' && params))
}
