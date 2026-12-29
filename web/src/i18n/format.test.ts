import { expect, it } from "vitest"

import { formatList } from "./format"

it("separates a Chinese conjunction from names in Latin letters", () => {
  expect(formatList("zh-CN", ["Traefik 反向代理", "Samba 域控制器与 DNS", "ANAS 用户门户"])).toBe("Traefik 反向代理、Samba 域控制器与 DNS 和 ANAS 用户门户")
  expect(formatList("zh-CN", ["反向代理", "门户"])).toBe("反向代理和门户")
  expect(formatList("zh-TW", ["反向代理", "LAM"])).toBe("反向代理和 LAM")
  expect(formatList("en", ["Traefik", "LAM"])).toBe("Traefik & LAM")
  expect(formatList("zh-CN", ["LAM"])).toBe("LAM")
})
