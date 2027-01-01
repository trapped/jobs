// Keep vendor text with the browser bundle. Include all non-optional
// production packages, even if the bundler removed unused exports.
import { readFile, readdir, writeFile } from 'node:fs/promises'
import path from 'node:path'

const read = (file) => readFile(file, 'utf8')
const lock = JSON.parse(await read('package-lock.json'))
const sections = ['Jobs browser dependencies']
for (const dir of Object.keys(lock.packages).sort()) {
  const pkg = lock.packages[dir]
  if (!dir || pkg.dev || pkg.optional) continue
  if (!dir.startsWith('node_modules/') || dir.split('/').includes('..') || pkg.link) {
    throw Error('Review the notice source for ' + dir)
  }
  const files = (await readdir(dir)).filter((name) =>
    /^(licen[cs]e|notice|copyright|copying|third.party|ofl)(\.[a-z]+)?$/i.test(name),
  )
  if (!files.some((name) => /^(licen[cs]e|copying|ofl)\b/i.test(name))) {
    throw Error('Missing license for ' + dir)
  }
  const label = dir.split('node_modules/').at(-1) + '@' + pkg.version
  for (const file of files.sort()) {
    sections.push(label + ' — ' + file + '\n\n' + (await read(path.join(dir, file))))
  }
}
await writeFile('dist/ui-notices.txt', sections.join('\n\n') + '\n')
