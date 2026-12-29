// REQUIREMENTS: CONSOLE-R-120 CONSOLE-R-121 CONSOLE-R-126
import { api } from "./client"
import { APIProblemError } from "./problems"
import type { components } from "./schema"

type ConfigCandidate = components["schemas"]["ConfigCandidate"]
type ConfigSnapshot = components["schemas"]["ConfigSnapshotResponse"]
type ConfigValidation = components["schemas"]["ConfigValidationResponse"]
type ConfigPut = components["schemas"]["ConfigPutResponse"]

export interface ConfigSnapshotResult {
  data: ConfigSnapshot
  etag: string | null
}

export interface ConfigPutResult {
  data: ConfigPut
  etag: string
}

// Old Gopeed releases omitted B from byte-based fields and treated the
// stored value as MiB. Normalize the presentation on both GET and PUT.
function normalizeSizeUnits(fields: ConfigSnapshot["fields"]) {
  for (const field of fields) {
    if (field.module !== "gopeed" || field.type !== "int") continue
    if (!["runtime_memory_budget_bytes", "controller_memory_limit_bytes", "min_free_bytes", "global_file_serve_bps"].includes(field.parameter)) continue
    field.format_hint = "size"
    field.units = ["B", "K", "M", "G"]
    if (field.label) field.label = field.label.replace(/\s*[（(](?:字节|位元組|バイト|바이트|[Bb]ytes|octets)(?:\/(?:s|秒|초))?[）)]$/, "")
  }
}

function requestOrigin(): string {
  return window.location.origin
}

function requireData<T>(data: T | undefined, error: unknown): T {
  if (error || data === undefined) throw new APIProblemError(error)
  return data
}

function validatorETag(validator: string): string {
  return `"${validator}"`
}

// Field labels and help come back in this language (CONSOLEUX-R-034).
export async function getWorkspaceConfig(workspace: string, language: string): Promise<ConfigSnapshotResult> {
  const { data, error, response } = await api.GET("/api/v1/workspaces/{ws}/config", {
    params: { path: { ws: workspace } },
    headers: { "Accept-Language": language },
  })
  const snapshot = requireData(data, error)
  normalizeSizeUnits(snapshot.fields)
  const etag = response.headers.get("ETag")
  if (snapshot.managed && etag === null) throw new APIProblemError({ code: "config_response_invalid" })
  return { data: snapshot, etag }
}

export async function validateWorkspaceConfig(
  workspace: string,
  candidate: ConfigCandidate,
  csrf: string,
): Promise<ConfigValidation> {
  const { data, error } = await api.POST("/api/v1/workspaces/{ws}/config/validate", {
    params: { path: { ws: workspace }, header: { Origin: requestOrigin() } },
    headers: { "X-CSRF-Token": csrf },
    body: candidate,
  })
  return requireData(data, error)
}

export async function putWorkspaceConfig(
  workspace: string,
  candidate: ConfigCandidate,
  csrf: string,
  managed: boolean,
  etag: string | null,
  language: string,
): Promise<ConfigPutResult> {
  const header: {
    Origin: string
    "If-Match"?: string
    "If-None-Match"?: "*"
  } = { Origin: requestOrigin() }
  if (managed) {
    if (etag === null) throw new APIProblemError({ code: "config_precondition_required" })
    header["If-Match"] = etag
  } else {
    header["If-None-Match"] = "*"
  }
  const { data, error, response } = await api.PUT("/api/v1/workspaces/{ws}/config", {
    params: { path: { ws: workspace }, header },
    headers: { "X-CSRF-Token": csrf, "Accept-Language": language },
    body: candidate,
  })
  const saved = requireData(data, error)
  normalizeSizeUnits(saved.fields)
  return { data: saved, etag: response.headers.get("ETag") ?? validatorETag(saved.validator) }
}
