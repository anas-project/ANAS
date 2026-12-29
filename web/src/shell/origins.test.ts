import { describe, expect, it } from "vitest"

import { groupRecoveryOrigins } from "./origins"

describe("direct recovery origins", () => {
  it("puts the management name and LAN addresses first and folds the rest", () => {
    const at = (host: string) => `https://${host}:18080`
    expect(groupRecoveryOrigins([
      at("[2001:db8::20]"), at("127.0.0.1"), at("172.17.0.1"), at("172.21.0.1"), at("192.168.1.20"), at("[::1]"),
      at("[fe80::1a2b:3c4d]"), at("[fd42:1:2:3::1]"), at("[fd00::1234:5678]"), at("anas.example.test"), at("169.254.3.4"), at("localhost"),
    ])).toEqual({
      primary: [at("anas.example.test"), at("192.168.1.20"), at("[2001:db8::20]"), at("[fd00::1234:5678]")],
      other: [at("127.0.0.1"), at("172.17.0.1"), at("172.21.0.1"), at("[::1]"), at("[fe80::1a2b:3c4d]"), at("[fd42:1:2:3::1]"), at("169.254.3.4"), at("localhost")],
    })
  })

  it("keeps private LANs that only look like Docker and never hides everything", () => {
    expect(groupRecoveryOrigins(["http://172.16.0.1:18080", "http://172.20.5.9:18080"]).other).toEqual([])
    expect(groupRecoveryOrigins(["http://127.0.0.1:18080"])).toEqual({ primary: ["http://127.0.0.1:18080"], other: [] })
  })
})
