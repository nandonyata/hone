import { useEffect, useRef } from 'react'
import * as monaco from 'monaco-editor/editor/editor.api.js'
import 'monaco-editor/editor/contrib/suggest/browser/suggestController.js'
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

export default function Editor({ source, language, filename, onChange, goAssist = false }) {
  const host = useRef(null)
  const editor = useRef(null)
  const initialSource = useRef(source)
  const hasLocalEdits = useRef(false)
  const applyingSavedSource = useRef(false)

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
    const subscription = instance.onDidChangeModelContent(() => {
      if (!applyingSavedSource.current) {
        hasLocalEdits.current = true
        onChange(instance.getValue())
      }
    })
    return () => {
      editor.current = null
      subscription.dispose()
      instance.dispose()
      model.dispose()
    }
  }, [language, filename, onChange])

  useEffect(() => {
    const instance = editor.current
    const enabled = language === 'go' && goAssist
    instance.updateOptions({
      quickSuggestions: enabled ? { other: 'on', comments: 'off', strings: 'off' } : false,
      suggestOnTriggerCharacters: enabled,
      acceptSuggestionOnEnter: enabled ? 'on' : 'off',
    })
    if (!enabled) {
      instance.trigger('hone', 'hideSuggestWidget', null)
      return
    }

    const activeModel = instance.getModel()
    const completions = import('./goCompletion.js').catch(() => null)
    const provider = monaco.languages.registerCompletionItemProvider('go', {
      triggerCharacters: ['.'],
      async provideCompletionItems(model, position, _context, token) {
        if (model !== activeModel) return { suggestions: [] }
        const version = model.getVersionId()
        const index = await completions
        if (!index || token.isCancellationRequested || model.isDisposed() || model.getVersionId() !== version) {
          return { suggestions: [] }
        }
        const list = index.goCompletions(model.getValue(), model.getOffsetAt(position))
        if (!list) return { suggestions: [] }

        const start = model.getPositionAt(list.start)
        const end = model.getPositionAt(list.end)
        const range = monaco.Range.fromPositions(start, end)
        const kinds = monaco.languages.CompletionItemKind
        const kindFor = { function: kinds.Function, const: kinds.Constant, type: kinds.Class, var: kinds.Variable }
        const suggestions = []
        for (const pkg of list.packages) {
          const edit = pkg.edit && {
            range: monaco.Range.fromPositions(model.getPositionAt(pkg.edit.offset)),
            text: pkg.edit.text,
          }
          for (const [name, kind] of Object.entries(pkg.symbols)) {
            suggestions.push({
              label: { label: name, description: pkg.path },
              kind: kindFor[kind],
              detail: edit ? `Add import "${pkg.path}"` : pkg.path,
              insertText: name,
              range,
              additionalTextEdits: edit ? [edit] : undefined,
            })
          }
        }
        return { suggestions }
      },
    })
    return () => provider.dispose()
  }, [goAssist, language, filename, onChange])

  useEffect(() => {
    const instance = editor.current
    if (instance && !hasLocalEdits.current && instance.getValue(monaco.editor.EndOfLinePreference.LF) !== source.replace(/\r\n/g, '\n')) {
      applyingSavedSource.current = true
      try {
        instance.setValue(source)
      } finally {
        applyingSavedSource.current = false
      }
    }
  }, [source])

  return <div className="editor-host" ref={host} />
}
