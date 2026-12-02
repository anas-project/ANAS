// TEST_CASES: LLNG-READY-T-014
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { pathToFileURL } = require("node:url");
const { verifyLogout, remoteKeys, logoutEvent, policyEvent } = require("./oidc-verifier");
const issuer = "https://auth.test/", client = "meshcentral", now = 1800000000;

async function fixture(alg = "RS256") {
  const jose = await import(pathToFileURL(require.resolve("jose")).href);
  const pair = await jose.generateKeyPair(alg);
  const publicKey = await jose.exportJWK(pair.publicKey);
  publicKey.kid = "native-test";
  const keys = jose.createLocalJWKSet({ keys: [publicKey] });
  const claims = { iss: issuer, aud: client, iat: now, exp: now + 60, jti: "event-1", sub: "anchor-a", sid: "session-a", events: { [logoutEvent]: {} } };
  return {
    claims, options: { issuer, client, caep: true, keys, now },
    sign: (p = claims, header = {}) => new jose.SignJWT(p).setProtectedHeader({ alg, kid: publicKey.kid, ...header }).sign(pair.privateKey),
  };
}

test("real RSA and EC signatures bind issuer, client, session and subject", async () => {
  for (const alg of ["RS256", "ES256"]) {
    const f = await fixture(alg);
    assert.deepEqual(await verifyLogout(await f.sign(), f.options), { jti: "event-1", sid: "session-a", subject: "anchor-a", cutoff: 0 });
    const sidOnly = { ...f.claims }; delete sidOnly.sub;
    assert.equal((await verifyLogout(await f.sign(sidOnly), f.options)).subject, "");
    const token = await f.sign(), parts = token.split(".");
    parts[1] = Buffer.from(JSON.stringify({ ...f.claims, sid: "victim" })).toString("base64url");
    await assert.rejects(verifyLogout(parts.join("."), f.options));
    const other = await fixture(alg);
    await assert.rejects(verifyLogout(await other.sign(), f.options));
  }
});

test("signed but invalid logout claims and token substitutions are rejected", async () => {
  const f = await fixture();
  const changes = [
    { iss: issuer.slice(0, -1) }, { aud: "other-client" }, { aud: [client, "other" ] }, { azp: "other" },
    { exp: now }, { iat: now - 121 }, { iat: now + 31 }, { iat: now + 10, exp: now + 5 },
    { jti: "" }, { jti: "a".repeat(257) }, { sub: "" }, { sid: "" }, { nonce: null },
    { events: { [logoutEvent]: null } }, { events: { [logoutEvent]: [] } }, { events: { [logoutEvent]: { extra: 1 } } },
    { events: { [logoutEvent]: {}, unknown: {} } }, { events: {} },
  ];
  for (const change of changes) await assert.rejects(verifyLogout(await f.sign({ ...f.claims, ...change }), f.options));
  const noSession = { ...f.claims }; delete noSession.sid;
  await assert.rejects(verifyLogout(await f.sign(noSession), f.options));
  assert.equal((await verifyLogout(await f.sign({ ...f.claims, aud: [client, "other"], azp: client }), f.options)).sid, "session-a");
});

test("negotiated policy cutoff preserves fractional original time and binds sub_id", async () => {
  const f = await fixture();
  const policy = { initiating_entity: "policy", event_timestamp: now - 5.625 };
  const claims = { ...f.claims, sub_id: { format: "iss_sub", iss: issuer, sub: "anchor-a" }, events: { [logoutEvent]: {}, [policyEvent]: policy } };
  delete claims.sid;
  assert.equal((await verifyLogout(await f.sign(claims), f.options)).cutoff, now - 5.625);
  assert.equal((await verifyLogout(await f.sign({ ...claims, jti: "retry-new-jti", iat: now + 3 }), f.options)).cutoff, now - 5.625);
  await assert.rejects(verifyLogout(await f.sign(claims), { ...f.options, caep: false }));
  for (const change of [
    { sid: "session-a" }, { sub_id: { ...claims.sub_id, sub: "victim" } }, { sub_id: { ...claims.sub_id, iss: "https://other.test/" } },
    { events: { ...claims.events, [policyEvent]: { ...policy, event_timestamp: now + 31 } } },
    { events: { ...claims.events, [policyEvent]: { ...policy, initiating_entity: "user" } } },
  ]) await assert.rejects(verifyLogout(await f.sign({ ...claims, ...change }), f.options));
});

test("key endpoint and discovery issuer cannot bypass configured binding", async () => {
  for (const metadata of [
    { issuer: issuer.slice(0, -1), jwks_uri: "https://auth.test/keys" },
    { issuer, jwks_uri: "http://auth.test/keys" },
    { issuer, jwks_uri: "https://user:secret@auth.test/keys" },
    { issuer, jwks_uri: "https://auth.test/keys#fragment" },
  ]) await assert.rejects(remoteKeys(metadata, issuer));
});
