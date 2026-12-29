// The server lists every address it listens on, including ones that work only
// on the server itself or inside containers. The access page shows the ones an
// operator can use first and folds the rest.
export interface GroupedOrigins {
  primary: string[]
  other: string[]
}

type Rank = 0 | 1 | 2 | "other"

function rank(origin: string): Rank {
  let host: string
  try {
    host = new URL(origin).hostname.replace(/^\[|\]$/g, "").toLowerCase()
  } catch {
    return 2
  }
  const v4 = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(host)
  if (v4) {
    const [a, b, c, d] = v4.slice(1).map(Number) as [number, number, number, number]
    if (a === 127 || (a === 169 && b === 254)) return "other"
    // Docker's default bridges: the gateway address of 172.17 to 172.31.
    if (a === 172 && b >= 17 && b <= 31 && c === 0 && d === 1) return "other"
    return 1
  }
  if (host.includes(":")) {
    // Loopback, link-local fe80::/10, and the ::1 gateway that Docker and
    // Incus give a bridge on a private fc00::/7 network.
    if (host === "::1" || /^fe[89ab]/.test(host) || /^f[cd].*::1$/.test(host)) return "other"
    return 2
  }
  return host === "localhost" || host.endsWith(".localhost") ? "other" : 0
}

// Names first, then IPv4, then IPv6, otherwise in the server's order. When
// nothing else is left the folded addresses are the only way in, so they are
// shown directly.
export function groupRecoveryOrigins(origins: readonly string[]): GroupedOrigins {
  const ranked = origins.map((origin) => ({ origin, rank: rank(origin) }))
  const other = ranked.filter((item) => item.rank === "other").map((item) => item.origin)
  const primary = ([0, 1, 2] as const).flatMap((want) => ranked.filter((item) => item.rank === want).map((item) => item.origin))
  return primary.length === 0 ? { primary: other, other: [] } : { primary, other }
}
