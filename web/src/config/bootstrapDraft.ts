// REQUIREMENTS: CONSOLEUX-R-053 CONSOLEUX-R-057
// Only the current bootstrap tab owns this draft. Never persist credentials.
import { getWorkspaceConfig, type ConfigSnapshotResult } from "../api/config"
import { APIProblemError } from "../api/problems"
import { credentialFields } from "./controls"
import { cloneConfig, documentValue, fieldModuleSelected, removeDocumentValue, setDocumentValue, type ConfigDocument, type ConfigField, type SensitiveOperation } from "./model"

// Published Gopeed r2 still requires explicit capacity inputs. Keep those
// defaults out of the user's draft and supply them only to that older schema.
export function setupFields(workspace: string, fields: ConfigField[]): ConfigField[] {
  const mib = 1024 ** 2
  const legacy: Record<string, string | number> = {
    max_users: 8, max_running_users: 2, revocation_max_seconds: 300,
    runtime_memory_budget_bytes: 1280 * mib, controller_memory_limit_bytes: 256 * mib,
    global_file_serve_bps: 8 * mib, min_free_bytes: 2048 * mib,
    default_user_policy: JSON.stringify({
      max_running_tasks: 2, memory_limit_bytes: 512 * mib, cpu_limit_millicores: 1000,
      pids_limit: 128, storage_quota_bytes: 100 * 1024 * mib, file_serve_bps: 4 * mib,
    }),
    service_api_workspace: workspace,
  }
  return fields.map(field => {
    if (field.module !== "gopeed" || !field.editable || field.sensitive || !field.input_required) return field
    const value = field.setup_value ?? legacy[field.parameter]
    if (value === undefined) return field
    const host = field.parameter.startsWith("service_api_")
    return { ...field, setup_value: String(value), default: String(value), has_default: true,
      default_source: host ? "host" : "static", input_required: false }
  })
}

export function applySetupValues(config: ConfigDocument, fields: ConfigField[]) {
  for (const field of fields) {
    if (field.module !== "gopeed" || !field.setup_value || !field.editable || field.sensitive ||
        !fieldModuleSelected(config, field) || documentValue(config, field.document_path).present) continue
    setDocumentValue(config, field.document_path, field.type === "int" ? Number(field.setup_value) : field.setup_value)
  }
}

// Older init templates pinned both namespaces to the same example. Only
// unpin that initial pair, never an independently configured AD domain.
export function inheritInitialDomain(config: ConfigDocument, fields: ConfigField[]) {
  const ad = fields.find(field => field.path === "samba_dc.domain")
  if (ad?.editable && documentValue(config, ad.document_path).value === "example.test" &&
      documentValue(config, ["global", "base_domain"]).value === "example.test" &&
      documentValue(config, ["global", "email"]).value === "admin@example.test") {
    removeDocumentValue(config, ad.document_path)
  }
}

interface Draft {
  workspace: string
  etag: string | null
  config: ConfigDocument
  operations: Record<string, SensitiveOperation>
  values: Record<string, string>
}

let pending: Draft | null = null

export function bootstrapDraft() {
  return pending
}

export function clearBootstrapDraft() {
  pending = null
}

export async function getBootstrapConfig(workspace: string, language: string): Promise<ConfigSnapshotResult> {
  const result = await getWorkspaceConfig(workspace, language)
  if (result.data.gopeed_setup) {
    // The bootstrap service derives these values from trusted host settings
    // and the confirmed domain, even for older published module schemas.
    result.data.fields = result.data.fields.filter(field =>
      field.module !== "gopeed" || !["service_api_url", "service_api_workspace", "service_api_credentials_dir"].includes(field.parameter))
  }
  result.data.fields = setupFields(workspace, result.data.fields)
  if (pending?.workspace === workspace) {
    if (pending.etag !== result.etag) throw new APIProblemError({ code: "config_precondition_failed" })
    result.data.config = cloneConfig(pending.config)
  } else if (documentValue(result.data.config, ["global", "email"]).value === "admin@example.test") {
    inheritInitialDomain(result.data.config, result.data.fields)
    if (documentValue(result.data.config, ["global", "base_domain"]).value === "example.test") {
      removeDocumentValue(result.data.config, ["global", "base_domain"])
    }
    removeDocumentValue(result.data.config, ["global", "email"])
  }
  // The resolver requires a DNS vendor for a deployment-wide updater,
  // including when internal certificates do not require DNS validation.
  if (documentValue(result.data.config, ["dynamic_dns", "provider"]).value) {
    const vendor = result.data.fields.find(field => field.path === "dynamic_dns.dns_provider")
    if (vendor) vendor.input_required = true
  }
  return result
}

export function stageBootstrapConfig(
  workspace: string, etag: string | null, config: ConfigDocument, fields: ConfigField[],
  changes: Record<string, SensitiveOperation> = {}, inputs: Record<string, string> = {},
) {
  const previous = pending?.workspace === workspace ? pending : null
  if (previous && previous.etag !== etag) throw new APIProblemError({ code: "config_precondition_failed" })
  const operations: Draft["operations"] = {}
  const values: Draft["values"] = {}
  // Drop secrets when removing a Module or changing DNS providers.
  const selected = fields.filter(field => fieldModuleSelected(config, field))
  for (const field of credentialFields(selected, config, () => "")) {
    if (!field.sensitive) continue
    const path = field.path
    const operation = changes[path] ?? previous?.operations[path]
    if (!operation || operation === "unchanged") continue
    if (operation === "set") {
      const value = inputs[path] ?? previous?.values[path] ?? ""
      // A blank new password is not a request to clear a stored secret.
      if (!value) {
        if (field.input_required && !previous?.operations[path] && field.sensitive_state !== "set") continue
        throw new APIProblemError({ code: "config_sensitive_value_required" })
      }
      values[path] = value
    }
    operations[path] = operation
  }
  pending = { workspace, etag, config: cloneConfig(config), operations, values }
}
