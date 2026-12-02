// TEST_CASES: LLNG-READY-T-014
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { EventEmitter } = require("node:events");
const { pathToFileURL } = require("node:url");
const { OIDCState } = require("./oidc-state");
const { OIDCSession, browserCookie } = require("./oidc-session");
const { logoutEvent, policyEvent } = require("./oidc-verifier");
const issuer = "https://auth.test/", client = "meshcentral", origin = "https://mesh.test:9000";
const a = "11111111-1111-1111-1111-111111111111", b = "22222222-2222-2222-2222-222222222222";
const uid = anchor => "user//~oidc:" + anchor;
class Socket extends EventEmitter {
  constructor() { super(); this.readyState = 1; }
  terminate() { this.readyState = 3; this.emit("close"); }
}
function response() {
  return { status: null, headers: {}, set(v) { Object.assign(this.headers, v); }, append(k, v) { (this.headers[k] ||= []).push(v); }, sendStatus(v) { this.status = v; }, redirect(code, url) { this.status = code; this.location = url; } };
}
function request(session = {}) { return { session, headers: { host: new URL(origin).host }, secure: true, query: {} }; }
function fixture(t) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "anas-mesh-session-"));
  let now = 1800000000;
  const file = path.join(directory, "state.json");
  const state = new OIDCState(file, issuer, client, () => now);
  const session = new OIDCSession({ issuer, client, origin, anchorAttribute: "anasIdentityAnchor", caep: true, state, now: () => now });
  session.endSession = issuer + "logout";
  t.after(() => { session.dispose(); fs.rmSync(directory, { force: true, recursive: true }); });
  function grant(anchor, x, sid, issued = now) {
    const req = request({ userid: uid(anchor), x });
    req.user = { anasOIDCIdentity: session.identity({ claims: () => ({ iss: issuer, aud: client, sub: anchor, sid, iat: issued, exp: now + 60 }) }, { sub: anchor, anasIdentityAnchor: anchor }) };
    assert.equal(session.grant(req, req.session.userid), true);
    return req;
  }
  return { session, state, file, grant, now: () => now, advance: n => { now += n; } };
}

test("native cookie, relay and existing sockets share exact sid revocation across restart", async t => {
  const f = fixture(t);
  f.grant(a, "x-one", "sid-one"); f.grant(a, "x-two", "sid-two"); f.grant(b, "x-other", "sid-one");
  const control = new Socket(), relay = new Socket(), peer = new Socket(), other = new Socket();
  assert.equal(f.session.track(control, uid(a), "x-one"), true);
  assert.equal(f.session.trackCookie(relay, { userid: uid(a), x: "x-one" }), true);
  f.session.track(peer, uid(a), "x-two"); f.session.track(other, uid(b), "x-other");
  f.state.revoke("logout", "sid-one", a);
  await f.session.closeDenied();
  assert.equal(control.readyState, 3); assert.equal(relay.readyState, 3);
  assert.equal(peer.readyState, 1); assert.equal(other.readyState, 1);
  assert.equal(f.session.cookieAllowed({ userid: uid(a), x: "x-one" }), false);
  assert.equal(f.session.cookieAllowed({ ruserid: uid(a), x: "x-one" }), false);
  assert.equal(f.session.sessionAllowed({ z: uid(a) + "/x-one" }), false);
  assert.equal(f.session.cookieAllowed({ userid: uid(a) }), false);
  assert.equal(f.session.allowed(uid(a), "unknown-legacy-cookie"), false);
  const reopened = new OIDCState(f.file, issuer, client, f.now);
  assert.equal(reopened.allowed(uid(a), "x-one"), false);
  assert.equal(reopened.allowed(uid(a), "x-two"), true);
});

test("local-first logout binds state to both native anonymous cookie and browser cookie", async t => {
  const f = fixture(t), req = f.grant(a, "x-one", "sid-one"), other = f.grant(a, "x-two", "sid-two");
  const ws = new Socket(); f.session.track(ws, uid(a), "x-one");
  // No provider request occurs during local invalidation, even if IAM is down.
  const res = response(); await f.session.logout(req, res);
  assert.equal(res.status, 303); assert.equal(ws.readyState, 3);
  assert.equal(f.session.allowed(uid(a), "x-one"), false);
  assert.equal(f.session.sessionAllowed(other.session), true);
  assert.equal(req.session.userid, undefined);
  const url = new URL(res.location);
  assert.equal(url.searchParams.get("client_id"), client);
  assert.equal(url.searchParams.get("post_logout_redirect_uri"), origin + "/anas-oidc/logout-callback");
  assert.equal(url.searchParams.has("id_token_hint"), false);
  const cookie = res.headers["Set-Cookie"][0];
  assert.match(cookie, /Path=\/; Max-Age=300; Secure; HttpOnly; SameSite=Lax$/);
  req.query.state = url.searchParams.get("state"); req.headers.cookie = cookie.split(";")[0];
  const wrong = request(structuredClone(req.session)); wrong.query.state = req.query.state; wrong.headers.cookie = browserCookie + "=" + "Z".repeat(43);
  const rejected = response(); f.session.callback(wrong, rejected); assert.equal(rejected.status, 403);
  const foreign = request({}); foreign.query = req.query; foreign.headers.cookie = req.headers.cookie;
  const denied = response(); f.session.callback(foreign, denied); assert.equal(denied.status, 403);
  const saved = structuredClone(req.session), result = response(); f.session.callback(req, result);
  assert.equal(result.status, 303); assert.equal(result.location, "/login");
  req.session = saved;
  const replay = response(); f.session.callback(req, replay); assert.equal(replay.status, 403);
  const newer = f.grant(a, "x-new", "sid-new"); newer.query = req.query; newer.headers.cookie = req.headers.cookie;
  const late = response(); f.session.callback(newer, late); assert.equal(late.status, 409);
  assert.equal(newer.session.userid, uid(a)); assert.equal(f.session.sessionAllowed(newer.session), true);
});

test("real signed receiver closes old connections before acknowledgement and keeps original policy cutoff", async t => {
  const f = fixture(t), jose = await import(pathToFileURL(require.resolve("jose")).href);
  const pair = await jose.generateKeyPair("RS256"), key = await jose.exportJWK(pair.publicKey);
  key.kid = "receiver-test"; f.session.keys = jose.createLocalJWKSet({ keys: [key] });
  const sign = p => new jose.SignJWT(p).setProtectedHeader({ alg: "RS256", kid: key.kid }).sign(pair.privateKey);
  f.grant(a, "x-old", "sid-old", f.now() - 10); f.grant(b, "x-other", "sid-other");
  const ws = new Socket(); f.session.track(ws, uid(a), "x-old");
  const cutoff = f.now() - 5.25;
  const claims = { iss: issuer, aud: client, iat: f.now(), exp: f.now() + 60, jti: "policy-one", sub: a,
    sub_id: { format: "iss_sub", iss: issuer, sub: a }, events: { [logoutEvent]: {}, [policyEvent]: { initiating_entity: "policy", event_timestamp: cutoff } } };
  const req = request(); req.body = { logout_token: await sign(claims) };
  const res = response(); await f.session.backchannel(req, res);
  assert.equal(res.status, 204); assert.equal(ws.readyState, 3);
  assert.equal(f.session.allowed(uid(b), "x-other"), true);
  assert.equal(f.session.cookieAllowed({ pid: "share", uid: uid(a), time: (cutoff - 1) * 1000 }), false);
  f.advance(1); f.grant(a, "x-new", "sid-new");
  req.body.logout_token = await sign({ ...claims, iat: f.now(), jti: "policy-retry" });
  const retry = response(); await f.session.backchannel(req, retry); assert.equal(retry.status, 204);
  assert.equal(f.session.allowed(uid(a), "x-new"), true);
  const tampered = request(); tampered.body = { logout_token: await sign({ ...claims, sub_id: { ...claims.sub_id, sub: b } }) };
  const denied = response(); await f.session.backchannel(tampered, denied); assert.equal(denied.status, 401);
  assert.equal(f.session.allowed(uid(b), "x-other"), true);
  fs.writeFileSync(f.file, "invalid", { mode: 0o600 });
  const unavailable = response(); await f.session.backchannel(req, unavailable); assert.equal(unavailable.status, 503);
});

test("native identity cannot fall back to names and transport trust cannot be forged", async t => {
  const f = fixture(t), p = { iss: issuer, aud: client, sub: a, sid: "sid", iat: f.now(), exp: f.now() + 60 };
  for (const change of [{ sub: "email@test" }, { sid: "" }, { iss: issuer.slice(0, -1) }, { aud: "other" }, { azp: "other" }, { iat: f.now() + 31 }]) {
    assert.throws(() => f.session.identity({ claims: () => ({ ...p, ...change }) }, { sub: a, anasIdentityAnchor: a }));
  }
  assert.throws(() => f.session.identity({ claims: () => p }, { sub: a, anasIdentityAnchor: b }));
  for (const req of [{ ...request(), secure: false }, { ...request(), headers: { host: "other.test" } }]) {
    const res = response(); await f.session.logout(req, res); assert.equal(res.status, 403);
  }
});
