import type { ComponentProps } from 'react'

import { cn } from '@/lib/utils'

/**
 * The title of a case or a shared step, as a field in its form. A long title wraps and the field grows with it, so the
 * whole title shows. It is still one line of text: Enter saves the form, as in an input, and a pasted line break
 * becomes a space. The form checks for itself if it can save: its save button can be in a tab that is not open.
 */
export function TitleField({ className, onValue, ...props }: Omit<ComponentProps<'textarea'>, 'onChange' | 'onKeyDown' | 'rows'> & { onValue: (title: string) => void }) {
  return (
    <textarea
      aria-label="Title"
      rows={1}
      onChange={(e) => onValue(e.target.value.replace(/\s*[\r\n]+\s*/g, ' '))}
      onKeyDown={(e) => {
        // Enter also ends a word in an input method (Japanese, Chinese): that one saves nothing. In Safari the
        // word has ended before that key press, and only the key code 229 tells it.
        if (e.key !== 'Enter' || e.nativeEvent.isComposing || e.keyCode === 229) return
        e.preventDefault()
        // The save button of the form, as the browser does for an input: a disabled one does nothing.
        const form = e.currentTarget.form
        const save = Array.from(form?.elements ?? []).find((b) => b instanceof HTMLButtonElement && b.type === 'submit')
        if (save instanceof HTMLButtonElement) save.click()
        else form?.requestSubmit()
      }}
      className={cn(
        'field-sizing-content block resize-none border py-0.5 font-display text-[26px] leading-tight font-semibold tracking-tight wrap-anywhere placeholder:text-muted-foreground/60',
        className,
      )}
      {...props}
    />
  )
}
