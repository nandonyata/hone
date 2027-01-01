import { useEffect, useRef } from 'react'
import * as monaco from 'monaco-editor/editor/editor.api.js'
import 'monaco-editor/basic-languages/monaco.contribution.js'
import EditorWorker from 'monaco-editor/editor/editor.worker.js?worker'

self.MonacoEnvironment = { getWorker: () => new EditorWorker() }

monaco.editor.defineTheme('hone-dark', {
  base: 'vs-dark',
  inherit: true,
  rules: [],
  colors: {
    'editor.background': '#111715',
    'editor.lineHighlightBackground': '#1a231f',
    'editorLineNumber.foreground': '#73837a',
    'editorLineNumber.activeForeground': '#a8e8ba',
    'editorCursor.foreground': '#a8e8ba',
  },
})

export default function Editor({ source, language, filename, onChange }) {
  const host = useRef(null)
  const editor = useRef(null)
  const initialSource = useRef(source)

  useEffect(() => {
    const known = monaco.languages.getLanguages().some((item) => item.id === language)
    const model = monaco.editor.createModel(initialSource.current, known ? language : 'plaintext')
    const instance = monaco.editor.create(host.current, {
      model,
      theme: 'hone-dark',
      ariaLabel: `Code editor: ${filename}`,
      automaticLayout: true,
      minimap: { enabled: false },
      fontSize: 14,
      fontFamily: 'ui-monospace, SFMono-Regular, Consolas, monospace',
      lineHeight: 24,
      padding: { top: 16, bottom: 16 },
      wordWrap: 'on',
      scrollBeyondLastLine: false,
      tabSize: 4,
      insertSpaces: true,
      quickSuggestions: false,
      suggestOnTriggerCharacters: false,
      wordBasedSuggestions: 'off',
      inlineSuggest: { enabled: false },
      parameterHints: { enabled: false },
      snippetSuggestions: 'none',
      acceptSuggestionOnEnter: 'off',
      tabCompletion: 'off',
      autoClosingBrackets: 'never',
      autoClosingQuotes: 'never',
      autoSurround: 'never',
      formatOnPaste: false,
      formatOnType: false,
    })
    editor.current = instance
    const subscription = instance.onDidChangeModelContent(() => onChange(instance.getValue()))
    return () => {
      editor.current = null
      subscription.dispose()
      instance.dispose()
      model.dispose()
    }
  }, [language, filename, onChange])

  useEffect(() => {
    const instance = editor.current
    if (instance && instance.getValue() !== source.replace(/\r\n/g, '\n')) {
      instance.setValue(source)
    }
  }, [source])

  return <div className="editor-host" ref={host} />
}
