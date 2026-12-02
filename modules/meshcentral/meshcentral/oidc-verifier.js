"use strict";

const { pathToFileURL } = require("node:url");
const { createRequire } = require("node:module");
// Resolve the explicitly pinned provider dependencies before any optional
// packages bundled by upstream MeshCentral.
const providerRequire = createRequire("/opt/meshcentral/ldap-deps/package.json");
const jose = import(pathToFileURL(providerRequire.resolve("jose")).href);
const logoutEvent = "http://schemas.openid.net/event/backchannel-logout";
const policyEvent = "https://schemas.openid.net/secevent/caep/event-type/session-revoked";
const reference = (v, max) => typeof v === "string" && v.length > 0 && v.length <= max && !/[\0\r\n]/.test(v);
const object = v => v !== null && typeof v === "object" && !Array.isArray(v);

async function remoteKeys(metadata, issuer) {
  if (metadata.issuer !== issuer) throw Error("OIDC issuer does not match binding");
  const url = new URL(metadata.jwks_uri);
  if (url.protocol !== "https:" || !url.hostname || url.username || url.password || url.hash) throw Error("OIDC key endpoint is invalid");
  return (await jose).createRemoteJWKSet(url, { timeoutDuration: 5000, cooldownDuration: 10000, cacheMaxAge: 300000 });
}

async function verifyLogout(raw, { issuer, client, caep, keys, now = Date.now() / 1000 }) {
  if (!reference(raw, 16384)) throw Error("OIDC logout is invalid");
  const { payload: p } = await (await jose).jwtVerify(raw, keys, {
    algorithms: ["RS256", "ES256"], issuer, audience: client,
    requiredClaims: ["iss", "aud", "exp", "iat", "jti"],
    currentDate: new Date(now * 1000), clockTolerance: 0,
  });
  const audience = typeof p.aud === "string" ? [p.aud] : p.aud;
  if (!Number.isFinite(p.iat) || p.iat < now - 120 || p.iat > now + 30 || !Number.isFinite(p.exp) || p.exp <= p.iat || !reference(p.jti, 256)
    || !Array.isArray(audience) || audience.some(v => !reference(v, 512)) || (audience.length > 1 && p.azp !== client) || ("azp" in p && p.azp !== client)
    || "nonce" in p || ("sub" in p && !reference(p.sub, 512)) || ("sid" in p && !reference(p.sid, 1024))
    || !object(p.events) || !object(p.events[logoutEvent]) || Object.keys(p.events[logoutEvent]).length !== 0) throw Error("OIDC logout claims are invalid");
  let cutoff = 0;
  if (policyEvent in p.events) {
    const policy = p.events[policyEvent], subject = p.sub_id;
    if (!caep || Object.keys(p.events).length !== 2 || !object(policy) || policy.initiating_entity !== "policy" || !Number.isFinite(policy.event_timestamp) || policy.event_timestamp <= 0 || policy.event_timestamp > p.iat + 30
      || !reference(p.sub, 512) || "sid" in p || !object(subject) || subject.format !== "iss_sub" || subject.iss !== issuer || subject.sub !== p.sub) throw Error("OIDC policy event is invalid");
    cutoff = policy.event_timestamp;
  } else if (Object.keys(p.events).length !== 1 || !reference(p.sid, 1024)) throw Error("OIDC logout session is missing");
  return { jti: p.jti, sid: p.sid || "", subject: p.sub || "", cutoff };
}

module.exports = { remoteKeys, verifyLogout, logoutEvent, policyEvent };
