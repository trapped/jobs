import { useEffect, useRef } from 'react'
import { EditorState } from '@codemirror/state'
import { EditorView, keymap, lineNumbers, highlightActiveLine } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, defaultHighlightStyle, indentUnit, syntaxHighlighting } from '@codemirror/language'
import { python } from '@codemirror/lang-python'
import { javascript } from '@codemirror/lang-javascript'
import type { Language } from './runtime'

export default function Editor({
  language,
  initial,
  change,
  run,
}: {
  language: Language
  initial: string
  change: (code: string) => void
  run: () => void
}) {
  const host = useRef<HTMLDivElement>(null)
  const handlers = useRef({ change, run })
  useEffect(() => {
    handlers.current = { change, run }
  }, [change, run])
  useEffect(() => {
    if (!host.current) return
    const editor = new EditorView({
      parent: host.current,
      state: EditorState.create({
        doc: initial,
        extensions: [
          EditorView.contentAttributes.of({
            'aria-label': 'Solution code',
            tabindex: '0',
            spellcheck: 'false',
            autocapitalize: 'off',
            autocorrect: 'off',
          }),
          lineNumbers(),
          highlightActiveLine(),
          history(),
          bracketMatching(),
          language === 'python' ? python() : javascript(),
          indentUnit.of(language === 'python' ? '    ' : '  '),
          syntaxHighlighting(defaultHighlightStyle),
          keymap.of([
            {
              key: 'Mod-Enter',
              run: () => {
                handlers.current.run()
                return true
              },
            },
            indentWithTab,
            ...defaultKeymap,
            ...historyKeymap,
          ]),
          EditorView.updateListener.of((update) => {
            if (update.docChanged) handlers.current.change(update.state.doc.toString())
          }),
        ],
      }),
    })
    return () => editor.destroy()
  }, [language, initial])
  return <div className="solutionEditor" ref={host} />
}
