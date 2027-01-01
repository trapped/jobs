import { execute, type RunInput } from './runtime'

self.onmessage = (event: MessageEvent<RunInput>) => {
  void execute(event.data)
    .then((results) => self.postMessage(results))
    .catch(() => self.postMessage(null))
}
