// Check the production bundle without requesting any remote asset or opening checkout.
import { createHash } from 'node:crypto'
import { mkdir, readFile, readdir, writeFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'

const dist = fileURLToPath(new URL('../../backend/internal/web/dist/', import.meta.url))
const digest = bytes => createHash('sha256').update(bytes).digest('hex')
async function inventory(root) {
  const files = new Map()
  for (const entry of await readdir(root, { withFileTypes: true, recursive: true })) {
    assert(!entry.isSymbolicLink(), 'No symlinks allowed in release')
    if (entry.isDirectory()) continue
    const name = join(entry.parentPath, entry.name).slice(resolve(root).length + 1)
    assert(entry.isFile() && !/^(?:\.|.*\/\.)|\.map$/.test(name), name)
    files.set(name, await readFile(join(root, name)))
  }
  return files
}

function check(files) {
  for (const file of ['index.html', 'theme-init.js', '_worker.js', '_headers']) assert(files.has(file), file)
  for (const prefix of ['HomeView-', 'LoginView-', 'ShopView-', 'PaymentView-', 'AdminOrdersView-', 'OrderLookupView-', 'A9PaymentDialog']) {
    assert([...files.keys()].some(k => k.startsWith('assets/' + prefix) && k.endsWith('.js')), prefix)
  }
  for (const [path, bytes] of files) {
    if (!/\.(js|html|css)$/.test(path)) continue
    const text = bytes.toString()
    if (path.startsWith('assets/')) assert(bytes.length && !/^\s*<(?:!doctype|html)/i.test(text), path)
    // Includes the Vite preload table, dynamic imports and CSS dependencies.
    for (const [, asset] of text.matchAll(/["'(](?:\/?assets\/|\.\/)([\w.-]+-[\w-]{8}\.(?:js|css))["')]/g)) {
      assert(files.has('assets/' + asset), path + ' requires ' + asset)
    }
  }
}

async function save(parent, phase, files) {
  const dir = join(parent, phase)
  await mkdir(dir)
  const manifest = {}
  for (const [name, bytes] of files) {
    const target = join(dir, name)
    await mkdir(join(target, '..'), { recursive: true })
    await writeFile(target, bytes, { flag: 'wx' })
    manifest[name] = digest(bytes)
  }
  await writeFile(dir + '.json', JSON.stringify(manifest, null, 2), { flag: 'wx' })
  const saved = await inventory(dir)
  assert.equal(saved.size, files.size)
  for (const [name, bytes] of saved) assert.equal(digest(bytes), manifest[name], name)
  console.log(phase, files.size, 'files verified')
}

const next = await inventory(dist)
check(next)
console.log('Verified checkout bundle and asset references:', next.size)
const [previous, manifest, output] = process.argv.slice(2)
if (previous || manifest || output) {
  assert(previous && manifest && output, 'Expected previous site, retained manifest and new output directory')
  const old = await inventory(resolve(previous))
  const expected = JSON.parse(await readFile(manifest, 'utf8'))
  assert.equal(old.size, Object.keys(expected).length)
  for (const [name, bytes] of old) assert.equal(digest(bytes), expected[name], name)
  const warm = new Map(old)
  const final = new Map(next)
  for (const [name, bytes] of next) {
    if (!name.startsWith('assets/')) continue
    if (old.has(name)) assert(old.get(name).equals(bytes), 'Immutable URL collision: ' + name)
    warm.set(name, bytes)
  }
  for (const [name, bytes] of old) if (name.startsWith('assets/')) final.set(name, bytes)
  check(warm)
  check(final)
  await mkdir(output)
  await save(output, 'warm', warm)
  await save(output, 'site', final)
}
