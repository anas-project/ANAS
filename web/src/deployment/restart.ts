// REQUIREMENTS: CONSOLEUX-R-066
// Saving the first configuration restarts anasd. The replacement daemon either
// continues bootstrap or, when a certificate and a finished deployment already
// exist, starts in enrollment, where the configuration routes no longer exist.
import { api } from "../api/client"
import type { components } from "../api/schema"

type ConsoleState = components["schemas"]["ConsoleRuntimeState"]

export const restartTimeoutMs = 90_000
const requestTimeoutMs = 10_000

async function readConsoleState(): Promise<ConsoleState | null> {
  const { data } = await api.GET("/api/v1/system", { signal: AbortSignal.timeout(requestTimeoutMs) })
  return data?.console_state ?? null
}

function within<T>(request: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout>
  const limit = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error("timeout")), requestTimeoutMs)
  })
  return Promise.race([request, limit]).finally(() => clearTimeout(timer))
}

export type RestartResult<T> =
  | { kind: "ready"; value: T }
  | { kind: "state"; state: ConsoleState }
  | { kind: "timeout" }
  | { kind: "canceled" }

// Waits until read() returns a value, the console leaves bootstrap, or the
// deadline passes. The deadline is wall-clock time because browsers slow the
// timers of background tabs, and every request is bounded because one sent to
// a stopping daemon may never be answered.
export async function waitForConsoleRestart<T>(
  read: () => Promise<T | null>,
  canceled: () => boolean,
  readState: () => Promise<ConsoleState | null> = readConsoleState,
): Promise<RestartResult<T>> {
  const deadline = Date.now() + restartTimeoutMs
  do {
    await new Promise((resolve) => setTimeout(resolve, 1000))
    if (canceled()) return { kind: "canceled" }
    try {
      const state = await within(readState())
      if (canceled()) return { kind: "canceled" }
      if (state !== null && state !== "bootstrap") return { kind: "state", state }
      const value = state === null ? null : await within(read())
      if (canceled()) return { kind: "canceled" }
      if (value !== null) return { kind: "ready", value }
    } catch {
      // Not back yet.
    }
  } while (Date.now() < deadline)
  return { kind: "timeout" }
}
