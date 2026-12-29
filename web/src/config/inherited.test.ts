// @vitest-environment vue-host
// REQUIREMENTS: CONSOLEUX-R-037 CONSOLEUX-R-038 CONSOLEUX-R-061
import { expect, it } from "vitest"
import { createSSRApp } from "vue"
import { renderToString } from "vue/server-renderer"

import { messages } from "../i18n/messages"
import ConfigFieldControl from "./ConfigFieldControl.vue"
import { inheritedFields } from "./controls"
import type { ConfigField } from "./model"

const text = messages["zh-CN"]
function render(field: Record<string, unknown>): Promise<string> {
  return renderToString(createSSRApp(ConfigFieldControl, {
    field: {
      document_path: ["modules", "demo"], module: "demo", parameter: "value", type: "string", allowed_values: [], constraints: {},
      has_default: false, default_source: "inherited", input_required: false, sensitive: false, editable: true, effect: "reconcile", ...field,
    },
    value: { present: false, text: "" }, text, locale: "zh-CN", disabled: false, baseDomain: "home.test",
    secretOperation: "unchanged", secretValue: "", conflict: false, error: "",
  }))
}

it("shows the inherited value the server resolved, by its name", async () => {
  // The server sends inherited values with has_default false.
  const html = await render({ path: "lego.dns_provider", default: "cloudflare", options: [{ value: "cloudflare", label: "Cloudflare" }] })
  expect(html).toContain("继承全局：Cloudflare")
  expect(html).toContain(text.overrideInherited)
})

it("explains an inherited value that is only known at deployment", async () => {
  const html = await render({ path: "samba_dc.realm" })
  expect(html).toContain(text.inheritedUnknown)
  expect(html).not.toContain("—")
})

it("shows a global provider that is only in the unsaved draft", async () => {
  const options = [{ value: "cloudflare", label: "Cloudflare" }]
  const fields = [
    { path: "dynamic_dns.dns_provider", document_path: ["dynamic_dns", "dns_provider"], default_source: "none" },
    { path: "lego.dns_provider", document_path: ["modules", "lego", "config", "dns_provider"], default_source: "none", inherits_from: "dynamic_dns.dns_provider", options },
  ] as unknown as ConfigField[]
  const shown = (draft: Record<string, unknown>) => render({ type: "string", ...inheritedFields(fields, draft)[1] })
  const html = await shown({ dynamic_dns: { dns_provider: "cloudflare" } })
  expect(html).toContain("继承全局：Cloudflare")
  expect(html).toContain(text.overrideInherited)
  const empty = await shown({})
  expect(empty).toContain(text.inheritedUnknown)
  expect(empty).not.toContain(text.defaultEmpty)
})

it("locks an immutable field once the server marks it read-only", async () => {
  const field = { path: "global.base_domain", module: "global", parameter: "base_domain", effect: "immutable", default: "home.test", has_default: true, default_source: "static" }
  const before = await render({ ...field, editable: true, edit_command: "anas config set" })
  expect(before).toContain("<input")
  expect(before).toContain(text.lockAfterDeploy)
  const after = await render({ ...field, editable: false, edit_command: "migrate-service-domain" })
  expect(after).not.toContain("<input")
  expect(after).toContain(`>${text.effectLocked}<`)
  expect(after).not.toContain(text.lockAfterDeploy)
  expect(after).toContain(text.readOnlyLocked)
  expect(after).toContain("migrate-service-domain")
})
