import standardLibrary from './goStdlib.json' with { type: 'json' }

const byPath = new Map(standardLibrary.map((pkg) => [pkg.path, pkg]))
const byName = new Map()
for (const pkg of standardLibrary) {
  if (!byName.has(pkg.name)) byName.set(pkg.name, [])
  byName.get(pkg.name).push(pkg)
}

const identifier = /^[\p{L}_][\p{L}\p{Nd}_]*$/u
const selector = /([\p{L}_][\p{L}\p{Nd}_]*)\.([\p{L}_][\p{L}\p{Nd}_]*)?$/u
// Keep comments and literals intact so selectors inside them aren't treated as code.
const tokenPattern = /\/\/[^\r\n]*|\/\*[\s\S]*?(?:\*\/|$)|"(?:\\[^\r\n]|[^"\\\r\n])*"?|'(?:\\[^\r\n]|[^'\\\r\n])*'?|`[^`]*`?|[\p{L}_][\p{L}\p{Nd}_]*|:=|[^\s]/gu

export function goCompletions(source, offset) {
  const lineStart = source.lastIndexOf('\n', offset - 1) + 1
  const before = source.slice(lineStart, offset)
  const match = selector.exec(before)
  if (!match) return null

  const [, qualifier, prefix = ''] = match
  const tokens = [...source.matchAll(tokenPattern)].filter(([text]) => !text.startsWith('//') && !text.startsWith('/*'))
  const receiverIndex = tokens.findIndex((token) => token.index === lineStart + match.index && token[0] === qualifier)
  if (receiverIndex === -1 || tokens[receiverIndex - 1]?.[0] === '.') return null

  const header = readHeader(tokens)
  if (!header || receiverIndex < header.next || isLocalName(tokens, header.next, receiverIndex, qualifier)) {
    return null
  }
  const binding = header.imports.find((entry) => entry.name === qualifier)
  const matching = binding
    ? [byPath.get(binding.path)]
    : byName.get(qualifier)?.filter((pkg) => !header.imports.some((entry) => entry.path === pkg.path))
  if (!matching?.length) return null

  const packages = []
  for (const pkg of matching) {
    if (!pkg) continue
    const edit = binding ? null : importEdit(source, header, pkg.path)
    if (binding || edit) packages.push({ ...pkg, edit })
  }
  if (!packages.length) return null
  const suffix = /^[\p{L}\p{Nd}_]*/u.exec(source.slice(offset))[0]
  return { start: offset - prefix.length, end: offset + suffix.length, packages }
}

function readHeader(tokens) {
  if (tokens[0]?.[0] !== 'package' || !identifier.test(tokens[1]?.[0] ?? '')) return null

  const header = { imports: [], end: tokenEnd(tokens[1]), groupClose: null, next: 2 }
  let index = header.next
  if (tokens[index]?.[0] === ';') index++
  while (tokens[index]?.[0] === 'import') {
    index++
    if (tokens[index]?.[0] === '(') {
      index++
      while (tokens[index] && tokens[index][0] !== ')') {
        if (tokens[index][0] === ';') {
          index++
          continue
        }
        const entry = readImport(tokens, index)
        if (!entry) return null
        header.imports.push(entry)
        index = entry.next
      }
      if (!tokens[index]) return null
      header.groupClose = tokens[index].index
      header.end = tokenEnd(tokens[index++])
    } else {
      const entry = readImport(tokens, index)
      if (!entry) return null
      header.imports.push(entry)
      index = entry.next
      header.end = tokenEnd(tokens[index - 1])
    }
    if (tokens[index]?.[0] === ';') index++
  }
  header.next = index
  return header
}

function readImport(tokens, index) {
  const first = tokens[index]?.[0]
  const alias = first === '.' || identifier.test(first ?? '') ? first : null
  const pathIndex = alias ? index + 1 : index
  const spec = tokens[pathIndex]?.[0]
  if (!spec || !(/^"[^"\r\n]+"$/.test(spec) || /^`[^`]+`$/.test(spec))) return null

  let path = spec.slice(1, -1)
  if (spec[0] === '"') {
    // JSON decoding covers ordinary quoted paths and common escaped paths.
    try { path = JSON.parse(spec) } catch { return null }
  }
  const name = alias ?? byPath.get(path)?.name ?? path.split('/').at(-1)
  return { path, name, next: pathIndex + 1 }
}

function isLocalName(tokens, start, end, name) {
  // Avoid the common shadowing cases without trying to type-check the buffer.
  const scopes = [false]
  for (let i = start; i < end; i++) {
    const text = tokens[i][0]
    if (text === '{') scopes.push(false)
    if (text === '}' && scopes.length > 1) scopes.pop()
    if (text === name && (tokens[i + 1]?.[0] === ':=' || ['var', 'const', 'type', 'func'].includes(tokens[i - 1]?.[0]))) {
      scopes[scopes.length - 1] = true
    }
  }
  return scopes.some(Boolean)
}

function importEdit(source, header, path) {
  const eol = source.includes('\r\n') ? '\r\n' : '\n'
  const quoted = JSON.stringify(path)
  if (header.groupClose !== null) {
    const index = header.groupClose
    const lineStart = source.lastIndexOf('\n', index - 1) + 1
    if (source.slice(lineStart, index).trim() === '') {
      return { offset: lineStart, text: `\t${quoted}${eol}` }
    }
    return { offset: index, text: `${eol}\t${quoted}${eol}` }
  }

  // Keep trailing comments with the package or import declaration.
  const boundary = /^[ \t]*(?:\/\*[\s\S]*?\*\/[ \t]*)*(?:;|(?:\/\/[^\r\n]*)?(?:\r?\n|$))/.exec(source.slice(header.end))
  if (!boundary) return null
  const offset = header.end + boundary[0].length
  const separator = (boundary[0].endsWith('\n') ? '' : eol) + (header.imports.length ? '' : eol)
  const followingBreak = /^\r?\n/.test(source.slice(offset)) ? '' : eol
  return { offset, text: `${separator}import ${quoted}${eol}${followingBreak}` }
}

function tokenEnd(token) {
  return token.index + token[0].length
}
