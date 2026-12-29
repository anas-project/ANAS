import { expect, it } from "vitest"
import { bootstrapReview } from "./bootstrap"

function review(samba: Record<string, unknown>, mail = true) {
  const modules = { samba_dc: { config: samba }, ...(mail ? { mail: {} } : {}) }
  return bootstrapReview({ etag: null, data: {
    api_version: "anas.dev/api/v1", workspace_id: "lab", managed: true, fields: [],
    available_modules: Object.keys(modules), config: { global: { base_domain: "home.test" }, modules },
  } }, []).mail
}

it("previews only the selected mail directory and its effective numeric quotas", () => {
  expect(review({}, false)).toBeNull()
  expect(review({})).toEqual({ domain: "home.test", boxes: 2, aliases: 10, size: "2 GiB", rate: 30 })
  expect(review({ domain: "ad.test" })?.domain).toBe("ad.test")
  expect(review({ domain: "ad.test", mail_domain: "mail.test", mail_management_policy: JSON.stringify({
    max_additional: 0, max_aliases: 1, capacity_bytes: 1073741824, send_per_minute: 8, protected_addresses: ["admin@mail.test"],
  }) })).toEqual({ domain: "mail.test", boxes: 0, aliases: 1, size: "1 GiB", rate: 8 })
  expect(review({ mail_initial_snapshot_id: "operator-import" })).toBeNull()
  expect(review({ mail_management_policy: "invalid" })).toBeNull()
})

it("lists configured values, marks untouched defaults and leaves secrets out", () => {
  const field = (path: string, extra = {}) => ({
    path, document_path: path.split("."), module: "global", parameter: path.split(".")[1], type: "string", allowed_values: [],
    has_default: false, default_source: "none", constraints: {}, sensitive: false, input_required: false, editable: true, ...extra,
  })
  const configured = (timezone: string) => bootstrapReview({ etag: null, data: {
    api_version: "anas.dev/api/v1", workspace_id: "lab", managed: true, available_modules: [],
    config: { global: { base_domain: "home.test", timezone, token: "hidden-value" }, modules: {} },
    fields: [field("global.base_domain"), field("global.timezone", { default_source: "host" }), field("global.token", { sensitive: true, sensitive_state: "set" })],
  } } as never, []).configured
  expect(configured("UTC").map(({ path, value, isDefault }) => [path, value, isDefault])).toEqual([
    ["global.base_domain", "home.test", false], ["global.timezone", "UTC", true],
  ])
  expect(configured("Asia/Shanghai")[1]).toMatchObject({ value: "Asia/Shanghai", isDefault: false })
  expect(JSON.stringify(configured("UTC"))).not.toContain("hidden-value")
})
