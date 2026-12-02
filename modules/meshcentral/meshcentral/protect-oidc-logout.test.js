// TEST_CASES: LLNG-READY-T-012
"use strict";

const assert = require("node:assert/strict");
const test = require("node:test");
const vm = require("node:vm");
const { protectOIDCLogout } = require("./protect-oidc-logout.js");

// Reproduce the pinned upstream's shared strategy mutation and token-bearing
// logs. Two logins must leave the public discovery endpoint unchanged.
const upstream = `
function login(tokenset) {
                // Setup end session endpoint
                try {
                    strategy.issuer.end_session_endpoint = strategy.obj.client.endSessionUrl({ 'id_token_hint': tokenset });
                    logs.push(strategy.issuer.end_session_endpoint);
                } catch (error) { logs.push(JSON.stringify(tokenset)); }
                // Setup presets and groups, get groups from API if needed then return
}
function configuration() {
            parent.debug('verbose', 'OIDC: Saved Configuration: ' + JSON.stringify(strategy));
}
function logout() {
                parent.authLog('handleLogoutRequest', userStrategy.toUpperCase() + ': LOGOUT: ' + logouturl);
}
`;

function execute(source) {
  const logs = [], endpoint = "https://iam.example.invalid/logout";
  const strategy = {
    issuer: { end_session_endpoint: endpoint },
    client: { client_secret: "fixture-client-secret" },
    obj: { client: { endSessionUrl: p => endpoint + "?id_token_hint=" + p.id_token_hint } },
  };
  const context = vm.createContext({ strategy, logs, parent: { debug: (...args) => logs.push(args.join(" ")), authLog: (...args) => logs.push(args.join(" ")) }, userStrategy: "oidc", logouturl: endpoint + "?id_token_hint=fixture-user-b" });
  vm.runInContext(source + '; login("fixture-user-a"); login("fixture-user-b"); configuration(); logout();', context);
  return { logs: logs.join("\n"), endpoint: strategy.issuer.end_session_endpoint };
}

test("two logins retain discovery and do not log tokens or configuration secrets", () => {
  const old = execute(upstream);
  assert.match(old.logs, /fixture-user-a/);
  assert.match(old.logs, /fixture-client-secret/);
  assert.match(old.endpoint, /fixture-user-b/);
  const fixed = execute(protectOIDCLogout(upstream));
  assert.equal(fixed.endpoint, "https://iam.example.invalid/logout");
  assert.doesNotMatch(fixed.logs, /fixture-user-|fixture-client-secret/);
});

test("refuses duplicate patches and missing native anchors", () => {
  assert.throws(() => protectOIDCLogout(protectOIDCLogout(upstream)), /already applied/);
  for (const changed of [upstream.replace("Setup end session endpoint", "changed upstream section"), upstream.replace("OIDC: Saved Configuration:", "changed configuration log"), upstream.replace("': LOGOUT: '", "': changed log: '")]) {
    assert.throws(() => protectOIDCLogout(changed), /source changed/);
  }
});
