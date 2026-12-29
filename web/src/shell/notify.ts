// REQUIREMENTS: CONSOLEUX-R-016
// Transient notices in the corner of the shell. Failures stay until dismissed
// or the session ends;
// everything else fades after a few seconds.
import { reactive } from "vue"

export interface Notice {
  id: number
  kind: "info" | "success" | "error"
  text: string
  detail?: string
}

export const notices = reactive<Notice[]>([])

let nextID = 1
const fadeAfterMs = 6000

export function dismissNotice(id: number): void {
  const index = notices.findIndex((notice) => notice.id === id)
  if (index >= 0) notices.splice(index, 1)
}

// Failures have no timer, so the ones left when a session ends would greet the
// next sign-in as if they had just happened. The job list keeps them.
export function dismissErrorNotices(): void {
  for (let index = notices.length - 1; index >= 0; index -= 1) {
    if (notices[index]?.kind === "error") notices.splice(index, 1)
  }
}

export function notify(kind: Notice["kind"], text: string, detail?: string): number {
  const id = nextID++
  notices.push(detail === undefined ? { id, kind, text } : { id, kind, text, detail })
  if (kind !== "error") setTimeout(() => dismissNotice(id), fadeAfterMs)
  return id
}
