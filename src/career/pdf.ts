import { getDocument, GlobalWorkerOptions } from 'pdfjs-dist'
import type { TextItem } from 'pdfjs-dist/types/src/display/api'
import worker from 'pdfjs-dist/build/pdf.worker.min.mjs?url'

GlobalWorkerOptions.workerSrc = worker

// Some exports draw each row across both columns. Separate a recognizable
// profile sidebar only when its labels align and a clear gutter exists.
function sidebarSplit(items: TextItem[], width: number) {
  const left = (pattern: RegExp): number | undefined => {
    const x: unknown = items.find((item) => pattern.test(item.str.trim()))?.transform[4]
    return typeof x === 'number' ? x : undefined
  }
  const contact = left(/^(?:contact|contatti|contact information)$/i)
  const skills = left(/^(?:top skills|competenze principali)$/i)
  const main = left(/^(?:summary|experience|informazioni|esperienza|education|formazione)$/i)
  if (
    contact === undefined ||
    skills === undefined ||
    main === undefined ||
    Math.abs(contact - skills) > 20 ||
    main - contact < width * 0.2
  )
    return undefined
  const split = main - 6
  for (const item of items) {
    const x: unknown = item.transform[4]
    if (typeof x !== 'number' || (item.str.trim() && x < split && x + item.width > split)) return undefined
  }
  return split
}

function textOf(items: TextItem[], total: number) {
  let text = ''
  let y: number | undefined
  let right: number | undefined
  for (const item of items) {
    const top: unknown = item.transform[5]
    const left: unknown = item.transform[4]
    if (typeof top === 'number') {
      if (y !== undefined && Math.abs(top - y) > Math.max(3, item.height * 0.55) && !text.endsWith('\n'))
        text += '\n'
      y = top
    }
    // Some producers emit a text item per glyph. Only insert a space
    // when the gap is large enough to separate words on the same line.
    if (
      text &&
      !/\s$/.test(text) &&
      item.str &&
      !/^[\s,.:;)]/.test(item.str) &&
      (right === undefined || typeof left !== 'number' || left - right > Math.max(0.5, item.height * 0.12))
    )
      text += ' '
    right = typeof left === 'number' ? left + item.width : undefined
    text += item.str.replaceAll('\0', '')
    if (item.hasEOL && !text.endsWith('\n')) text += '\n'
    if (total + text.length > 24000)
      throw Error('This PDF contains more than 24,000 characters. Paste the sections you want to use.')
  }
  return text.replace(/[ \t]+$/gm, '').trim()
}

export async function readPDF(blob: Blob) {
  if (!blob.size || blob.size > 6 * 1024 * 1024) throw Error('Choose a PDF up to 6 MB.')
  const task = getDocument({
    data: await blob.arrayBuffer(),
    useWasm: false,
    disableFontFace: true,
    enableXfa: false,
    useSystemFonts: true,
  })
  const timer = setTimeout(() => {
    void task.destroy().catch(() => {})
  }, 20000)
  try {
    const doc = await task.promise
    if (doc.numPages > 30) throw Error('Use a PDF with up to 30 pages, or paste the relevant text.')
    const pages: string[] = []
    let sidebar = ''
    let total = 0
    for (let n = 1; n <= doc.numPages; n++) {
      const page = await doc.getPage(n)
      const { items } = await page.getTextContent()
      let spans = items.filter((item) => 'str' in item)
      const split =
        n === 1 && page.rotate === 0 ? sidebarSplit(spans, page.getViewport({ scale: 1 }).width) : undefined
      if (split !== undefined) {
        const side = (item: TextItem) => {
          const left: unknown = item.transform[4]
          return typeof left === 'number' && left < split
        }
        sidebar = textOf(spans.filter(side), total)
        total += sidebar.length + 2
        spans = spans.filter((item) => !side(item))
      }
      const text = textOf(spans, total)
      page.cleanup()
      pages.push(text)
      total += text.length + 2
    }
    // Append the sidebar after the body so it cannot interrupt a role
    // continuing over a page boundary.
    if (sidebar) pages.push(sidebar)
    const text = pages.join('\n\n').trim()
    if (!text)
      throw Error('No selectable text found. For a scan, paste the text or use a PDF with a text layer.')
    return text
  } catch (e: unknown) {
    if (e instanceof Error && e.name === 'PasswordException')
      throw Error('This PDF is locked. Choose an unlocked copy or paste its text.')
    if (
      e instanceof Error &&
      e.name === 'Error' &&
      /^(Use a PDF|This PDF contains|No selectable)/.test(e.message)
    )
      throw e
    throw Error('Could not read the PDF. Try another export or paste the text.')
  } finally {
    clearTimeout(timer)
    await task.destroy().catch(() => {})
  }
}
