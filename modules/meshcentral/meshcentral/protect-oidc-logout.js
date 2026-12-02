#!/usr/bin/env node
"use strict";

const fs = require("node:fs");

// The discovered endpoint belongs to the provider. Upstream 1.2.4 overwrites
// it on every login with a user's token set and subsequently logs that URL.
// Keep discovery immutable; the session receiver/state integration is separate.
function protectOIDCLogout(source) {
  const marker = "// ANAS: Keep the discovered OIDC logout endpoint immutable.";
  if (source.includes(marker)) throw new Error("MeshCentral OIDC logout protection already applied");
  const patches = [
    [
      /                \/\/ Setup end session endpoint\n[\s\S]*?(?=                \/\/ Setup presets and groups,)/g,
      "                " + marker + "\n\n",
    ],
    [
      "            parent.debug('verbose', 'OIDC: Saved Configuration: ' + JSON.stringify(strategy));",
      "            parent.debug('verbose', 'OIDC: Configuration ready.');",
    ],
    [
      "                parent.authLog('handleLogoutRequest', userStrategy.toUpperCase() + ': LOGOUT: ' + logouturl);",
      "                parent.authLog('handleLogoutRequest', userStrategy.toUpperCase() + ': sign-out initiated.');",
    ],
  ];
  for (const [needle, replacement] of patches) {
    const count = typeof needle === "string" ? source.split(needle).length - 1 : [...source.matchAll(needle)].length;
    if (count !== 1) throw new Error("MeshCentral OIDC logout source changed; review the pinned upstream patch");
    source = source.replace(needle, replacement);
  }
  return source;
}

if (require.main === module) {
  const filename = process.argv[2];
  if (!filename) throw new Error("usage: protect-oidc-logout.js WEBSERVER_JS");
  const source = fs.readFileSync(filename, "utf8").replace(/\r\n/g, "\n");
  fs.writeFileSync(filename, protectOIDCLogout(source));
}

module.exports = { protectOIDCLogout };
