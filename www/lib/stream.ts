import { API_PATH } from './consts'

function decodeLogLines(rawLines: string[]): string[] {
  const result: string[] = []
  for (const rawLine of rawLines) {
    const trimmed = rawLine.trim()
    if (!trimmed) continue
    let parsed: string = trimmed
    try {
      const jsonVal = JSON.parse(trimmed)
      if (typeof jsonVal === 'string') {
        parsed = jsonVal
      }
    } catch {
      parsed = trimmed
    }
    let decoded = parsed
    try {
      decoded = Buffer.from(parsed, 'base64').toString('utf-8')
    } catch {
      decoded = parsed
    }
    for (const sub of decoded.split('\n')) {
      const clean = sub.trim().replaceAll('\r', '').replaceAll('\t', '')
      if (clean) {
        result.push(clean)
      }
    }
  }
  return result
}

export const parseStreaming = async (
  controller: AbortController,
  id: string,
  pkgs: string[],
  onLog: (value: string) => void,
  onError?: (status: number) => void,
  onDone?: () => void,
) => {
  const decoder = new TextDecoder()
  const param: Record<string, string> = {
    id: id,
  }
  if (pkgs.length > 0) {
    param['pkgs'] = pkgs.join(',')
  }

  const response = await fetch(`${API_PATH}/log?${new URLSearchParams(param).toString()}`, {
    method: 'GET',
    headers: {
      'Content-Type': 'application/json',
      Accept: '*/*',
    },
    signal: controller.signal,
  })
  if (response.status !== 200) {
    onError?.(response.status)
    return
  } else {
    onError?.(200)
  }

  const reader = response.body?.getReader()
  if (!reader) {
    onDone?.()
    return
  }

  let pending = ''
  const accumulated: string[] = []
  const MAX_LINES = 5000

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) {
        if (pending.trim()) {
          accumulated.push(...decodeLogLines([pending]))
          onLog(accumulated.join('\n'))
        }
        onDone?.()
        break
      }
      pending += decoder.decode(value, { stream: true })
      const lines = pending.split('\n')
      pending = lines.pop() ?? ''
      const decoded = decodeLogLines(lines)
      if (decoded.length > 0) {
        accumulated.push(...decoded)
        if (accumulated.length > MAX_LINES) {
          accumulated.splice(0, accumulated.length - MAX_LINES)
        }
        onLog(accumulated.join('\n'))
      }
    }
  } finally {
    reader.releaseLock()
  }
}
