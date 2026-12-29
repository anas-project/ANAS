// REQUIREMENTS: CONSOLEUX-R-066
import { afterEach, beforeEach, expect, it, vi } from "vitest"
import { restartTimeoutMs, waitForConsoleRestart } from "./restart"

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

const never = () => new Promise<never>(() => {})
const running = () => false

it("continues once the restarted console reports the saved configuration", async () => {
  let reads = 0
  const read = async () => {
    reads += 1
    if (reads === 1) throw new Error("connection refused")
    return reads === 2 ? null : "saved"
  }
  const result = waitForConsoleRestart(read, running, async () => "bootstrap")
  await vi.advanceTimersByTimeAsync(3000)
  expect(await result).toEqual({ kind: "ready", value: "saved" })
})

it("reports that the console left bootstrap instead of waiting for a removed route", async () => {
  const read = vi.fn(async () => "never")
  const result = waitForConsoleRestart(read, running, async () => "enrollment")
  await vi.advanceTimersByTimeAsync(1000)
  expect(await result).toEqual({ kind: "state", state: "enrollment" })
  expect(read).not.toHaveBeenCalled()
})

it("ends at the deadline even when requests are never answered", async () => {
  for (const [read, state] of [[async () => null, never], [never, async () => "bootstrap" as const]] as const) {
    const result = waitForConsoleRestart(read, running, state)
    await vi.advanceTimersByTimeAsync(restartTimeoutMs + 20_000)
    expect(await result).toEqual({ kind: "timeout" })
  }
})

it("stops when the page moved on", async () => {
  const result = waitForConsoleRestart(async () => "saved", () => true, async () => "bootstrap")
  await vi.advanceTimersByTimeAsync(1000)
  expect(await result).toEqual({ kind: "canceled" })
})
