"use strict";

const assert = require("node:assert/strict");
const test = require("node:test");
const vm = require("node:vm");
const { exitOnDiscoveryFailure } = require("./patch-native-oidc.js");

// Reproduce the pinned upstream's discovery loop, which gives up on OIDC for
// the process lifetime after three failures.
const upstream = `
async function setup() {
            let issuer;
            let attempts = 0;
            const maxAttempts = 3;
            while (attempts < maxAttempts) {
                try {
                    issuer = await discover();
                    break; // Success!
                } catch (err) {
                    attempts++;
                    if (attempts >= maxAttempts) {
                        parent.addServerWarning(\`OIDC: Discovery failed. OIDC has been disabled for this domain. Error: \${err.message}\`);
                        return authStrategyFlags;
                    }
                }
            }
            return issuer;
}
`;

async function execute(source, failures) {
  let calls = 0;
  const context = vm.createContext({
    authStrategyFlags: 0,
    console: { log() {} },
    discover: async () => {
      calls += 1;
      if (calls <= failures) throw new Error("expected 200 OK, got: 404 Not Found");
      return "issuer";
    },
    parent: { addServerWarning() {} },
    process: { exit: (code) => { throw new Error(`exit ${code}`); } },
  });
  return vm.runInContext(source + "; setup()", context);
}

test("exits instead of disabling OIDC when discovery keeps failing", async () => {
  assert.equal(await execute(upstream, 3), 0);
  const fixed = exitOnDiscoveryFailure(upstream);
  await assert.rejects(execute(fixed, 3), /exit 1/);
  assert.equal(await execute(fixed, 2), "issuer");
});

test("refuses a changed upstream discovery failure path", () => {
  assert.throws(() => exitOnDiscoveryFailure(exitOnDiscoveryFailure(upstream)), /source anchor changed/);
});
