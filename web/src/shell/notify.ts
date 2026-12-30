// REQUIREMENTS: CONSOLEUX-R-016
// Transient notices in the corner of the shell. They leave the corner after a
// few seconds so they never keep covering a page's buttons. Failures then move
// to the top of the page, where they stay until dismissed or the session ends.
import { reactive } from "vue"

export interface Notice {
  id: number
  kind: "info" | "success" | "error"
  text: string
  detail?: string
  /** A failure that has left the corner for the top of the page. */
  docked?: boolean
}

export const notices = reactive<Notice[]>([])

let nextID = 1
const fadeAfterMs = 6000

export function dismissNotice(id: number): void {
  const index = notices.findIndex((notice) => notice.id === id)
  if (index >= 0) notices.splice(index, 1)
}

// Failures are not removed by a timer, so the ones left when a session ends would greet the
// next sign-in as if they had just happened. The job list keeps them.
export function dismissErrorNotices(): void {
  for (let index = notices.length - 1; index >= 0; index -= 1) {
    if (notices[index]?.kind === "error") notices.splice(index, 1)
  }
}

export function notify(kind: Notice["kind"], text: string, detail?: string): number {
  const id = nextID++
  notices.push(detail === undefined ? { id, kind, text } : { id, kind, text, detail })
  setTimeout(() => {
    if (kind !== "error") return dismissNotice(id)
    const notice = notices.find((item) => item.id === id)
    if (notice !== undefined) notice.docked = true
  }, fadeAfterMs)
  return id
}
