import { matchParts } from '@/lib/helpers'

/** A text with the search words in bold. */
export function Highlight({ text, words }: { text: string; words: string }) {
  return (
    <>
      {matchParts(text, words).map((p, i) =>
        p.hit ? (
          <b key={i} className="font-bold text-foreground">
            {p.text}
          </b>
        ) : (
          <span key={i}>{p.text}</span>
        ),
      )}
    </>
  )
}
