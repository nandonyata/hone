import assert from 'node:assert/strict'
import { test } from 'node:test'
import { goCompletions } from './goCompletion.js'

function complete(text) {
  const cursor = text.indexOf('│')
  const source = text.replace('│', '')
  return { source, list: goCompletions(source, cursor) }
}

function accept(source, list, member, path) {
  const pkg = list.packages.find((item) => item.path === path)
  assert.ok(pkg?.symbols[member], `expected ${member} from ${path}`)
  const result = source.slice(0, list.start) + member + source.slice(list.end)
  const edit = pkg.edit
  return edit ? result.slice(0, edit.offset) + edit.text + result.slice(edit.offset) : result
}

test('accepting fmt.Println adds the import and replaces the typed member', () => {
  const { source, list } = complete('package main // keep this\n\nfunc main() {\n\tfmt.Pr│intf("hello")\n}\n')
  assert.equal(accept(source, list, 'Println', 'fmt'),
    'package main // keep this\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello")\n}\n')
})

test('accepting a member adds to an existing group without moving its comment', () => {
  const { source, list } = complete('package main\r\n\r\nimport (\r\n\t"os" // files\r\n)\r\nfunc main() { http.│ }\r\n')
  assert.equal(accept(source, list, 'ListenAndServe', 'net/http'),
    'package main\r\n\r\nimport (\r\n\t"os" // files\r\n\t"net/http"\r\n)\r\nfunc main() { http.ListenAndServe }\r\n')
})

test('existing package aliases are respected without duplicate imports', () => {
  const { source, list } = complete('package main\nimport format "fmt"\nfunc main() { format.│ }')
  assert.equal(accept(source, list, 'Println', 'fmt'), 'package main\nimport format "fmt"\nfunc main() { format.Println }')
  assert.equal(complete('package main\nimport _ "fmt"\nfunc main() { fmt.│ }').list, null)
  assert.equal(complete('package main\nimport fmt "example.test/custom"\nfunc main() { fmt.│ }').list, null)
})

test('identical package names show distinct import paths', () => {
  const { list } = complete('package main\nfunc main() { rand.│ }')
  assert.deepEqual(list.packages.map((pkg) => pkg.path), ['crypto/rand', 'math/rand', 'math/rand/v2'])
})

test('comments, strings, chained selectors and locally declared names are ignored', () => {
  for (const line of ['// fmt.│', '/* fmt.│ */', '"fmt.│"', '`fmt.│`', 'value.fmt.│', 'fmt := logger; fmt.│']) {
    assert.equal(complete(`package main\nfunc main() {\n\t${line}\n}`).list, null, line)
  }
})
