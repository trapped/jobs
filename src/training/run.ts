import type { RunInput, Result } from './runtime'

export function runCases(input: RunInput, signal: AbortSignal) {
  return new Promise<Result[]>((resolve, reject) => {
    const worker = new Worker(new URL('./runner.ts', import.meta.url), { type: 'module' })
    const timer = setTimeout(
      () => stop('Time limit reached. Check for an infinite loop or a missing base case.'),
      9000,
    )
    function abort() {
      stop('Run stopped.')
    }
    function stop(message?: string) {
      clearTimeout(timer)
      signal.removeEventListener('abort', abort)
      worker.terminate()
      if (message) reject(Error(message))
    }
    signal.addEventListener('abort', abort)
    worker.onerror = () => stop('Could not start the local runner. Reload the page and try again.')
    worker.onmessage = (event: MessageEvent<Result[] | null>) => {
      stop()
      if (event.data) resolve(event.data)
      else
        reject(Error('The interpreter is unavailable on this device. Try reloading or switching languages.'))
    }
    worker.postMessage(input)
  })
}
