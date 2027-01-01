import type { Schema } from '../model'

export type Language = Schema['TrainingWork']['language']
export type RunInput = { language: Language; code: string; cases: Schema['Case'][] }
export type Result = { actual: string; error: string; log: string; pass: boolean }
type Execution = { value: unknown; log: string }

const limit = 16 * 1024 * 1024
const clip = (text: string) => (text.length > 900 ? text.slice(0, 900) + '…' : text)
// These interpreters have no host functions, file system, imports from the
// host or network bridge. The worker's outer deadline also covers VM startup.
async function python() {
  const { createRuntime, sessionOptions, run, toJs } = await import('@micro-monty/wasm')
  const runtime = await createRuntime()
  return async (code: string, args: string): Promise<Execution> => {
    const session = runtime.session(sessionOptions({ limits: { memory: limit } }))
    let log = ''
    session.setOutput((_, text) => {
      log = clip(log + text)
    })
    session.setupDone()
    const source =
      code + '\nfrom json import loads as __jobs_load\nsolve(*__jobs_load(' + JSON.stringify(args) + '))'
    const result = await run(session, source, { fuelBudget: 2000000, filename: 'solution.py' })
    if (result.kind === 'error') throw Error(result.progress.error.traceback || result.progress.error.message)
    if (result.kind !== 'complete')
      throw Error('Time limit reached. Check the loop condition or recursive base case.')
    const c = result.progress.completion
    if (!c || c.value === undefined) throw Error('Return a number, string, boolean or list from solve.')
    return { value: toJs(c.value), log }
  }
}
async function javascript() {
  const { newQuickJSWASMModuleFromVariant, shouldInterruptAfterDeadline } =
    await import('quickjs-emscripten-core')
  const { default: variant } = await import('@jitl/quickjs-singlefile-browser-release-sync')
  const vm = await newQuickJSWASMModuleFromVariant(variant)
  return (code: string, args: string): Execution => {
    const source = `let __jobs_log = "";
const console = {log: (...xs) => {if (__jobs_log.length < 900) __jobs_log += xs.join(" ") + "\\n";}};
${code}
;const __jobs_value = solve(...${args});
if (typeof __jobs_value === "number" && !Number.isFinite(__jobs_value)) throw Error("The result is not a finite number. Check indices and division.");
if (__jobs_value && typeof __jobs_value.then === "function") throw Error("Use a synchronous solve function.");
({value:__jobs_value, log:__jobs_log.slice(0,900)})`
    const result: unknown = vm.evalCode(source, {
      memoryLimitBytes: limit,
      maxStackSizeBytes: 512 * 1024,
      shouldInterrupt: shouldInterruptAfterDeadline(Date.now() + 450),
    })
    if (!result || typeof result !== 'object' || !('value' in result) || result.value === undefined)
      throw Error('Return a number, string, boolean or array from solve.')
    return { value: result.value, log: 'log' in result && typeof result.log === 'string' ? result.log : '' }
  }
}

export async function execute({ language, code, cases }: RunInput): Promise<Result[]> {
  const run = language === 'python' ? await python() : await javascript()
  const results: Result[] = []
  for (const item of cases) {
    try {
      const args: unknown = JSON.parse(item.arguments)
      if (!Array.isArray(args)) throw Error('Provide the function arguments as a JSON array.')
      const { value, log } = await run(code, JSON.stringify(args))
      if (value === null || value === undefined) throw Error('Missing return value. Use return in solve.')
      if ((typeof value === 'object' && !Array.isArray(value)) || typeof value === 'bigint')
        throw Error('Return a number, string, boolean or list from solve.')
      const actual = JSON.stringify(value)
      if (actual === undefined) throw Error('Missing return value. Use return in solve.')
      results.push({
        pass: item.expected !== '' && actual === JSON.stringify(JSON.parse(item.expected)),
        actual: clip(actual),
        error: '',
        log: clip(log),
      })
    } catch (e: unknown) {
      const message =
        e && typeof e === 'object' && 'message' in e && typeof e.message === 'string'
          ? e.message
          : 'Could not evaluate solve. Check the syntax and return value.'
      results.push({
        actual: '',
        pass: false,
        log: '',
        error: clip(message === 'interrupted' ? 'Time limit reached. Check your loop condition.' : message),
      })
      break
    }
  }
  return results
}
