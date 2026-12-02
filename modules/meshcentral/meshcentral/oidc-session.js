"use strict";

const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { OIDCState, ref } = require("./oidc-state");
const { remoteKeys, verifyLogout } = require("./oidc-verifier");
const callbackPath = "/anas-oidc/logout-callback";
const backchannelPath = "/anas-oidc/backchannel-logout";
const browserCookie = "__Host-anas-meshcentral-logout";
const random = () => crypto.randomBytes(32).toString("base64url");
const reference = (v, max) => typeof v === "string" && v.length > 0 && v.length <= max && !/[\0\r\n]/.test(v);
const canonicalAnchor = v => typeof v === "string" && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(v);
function oidcSubject(userid) {
  if (typeof userid !== "string") return null;
  const parts = userid.split("/");
  return parts.length === 3 && parts[0] === "user" && parts[2].startsWith("~oidc:") ? parts[2].slice(6) : null;
}
function flowCookie(req) {
  const matches = (req.headers.cookie || "").split(";").map(v => v.trim()).filter(v => v.startsWith(browserCookie + "="));
  if (matches.length !== 1) return "";
  const value = matches[0].slice(browserCookie.length + 1);
  return /^[A-Za-z0-9_-]{43}$/.test(value) ? value : "";
}
function privateHeaders(res) { res.set({ "Cache-Control": "no-store", "Referrer-Policy": "no-referrer" }); }
function setFlowCookie(res, value, maxAge) {
  res.append("Set-Cookie", `${browserCookie}=${value}; Path=/; Max-Age=${maxAge}; Secure; HttpOnly; SameSite=Lax`);
}

class OIDCSession {
  constructor({ issuer, client, origin, anchorAttribute, caep, state, now = () => Date.now() / 1000 }) {
    const url = new URL(origin);
    if (url.protocol !== "https:" || url.origin !== origin || url.username || url.password) throw Error("OIDC public origin is invalid");
    this.issuer = issuer; this.client = client; this.origin = origin;
    this.anchorAttribute = anchorAttribute; this.caep = caep; this.state = state; this.now = now;
    this.sockets = new Map(); this.keys = null; this.endSession = null;
    this.timer = setInterval(() => { this.closeDenied().catch(() => {}); }, 1000);
    this.timer.unref();
  }
  dispose() { clearInterval(this.timer); }
  async configure(metadata) {
    const endpoint = new URL(metadata.end_session_endpoint);
    if (endpoint.protocol !== "https:" || !endpoint.hostname || endpoint.username || endpoint.password || endpoint.hash) throw Error("OIDC logout endpoint is invalid");
    this.keys = await remoteKeys(metadata, this.issuer);
    this.endSession = endpoint.href;
  }
  identity(tokenset, profile) {
    // openid-client has already verified this TokenSet, including nonce and
    // signature. Never decode a caller-supplied bearer or cookie as identity.
    const p = tokenset.claims(), now = this.now();
    const aud = typeof p.aud === "string" ? [p.aud] : p.aud;
    if (!canonicalAnchor(p.sub) || profile.sub !== p.sub || profile[this.anchorAttribute] !== p.sub || p.iss !== this.issuer
      || !Array.isArray(aud) || !aud.includes(this.client) || (aud.length > 1 && p.azp !== this.client) || (p.azp !== undefined && p.azp !== this.client)
      || !reference(p.sid, 1024) || !Number.isFinite(p.iat) || p.iat <= 0 || p.iat > now + 30 || !Number.isFinite(p.exp) || p.exp <= now) throw Error("OIDC verified identity lacks revocation claims");
    return { subject: p.sub, sid: p.sid, issued: p.iat };
  }
  grant(req, userid) {
    const identity = req.user && req.user.anasOIDCIdentity;
    if (oidcSubject(userid) !== identity?.subject || !reference(req.session.x, 128)) return false;
    return this.state.grant(userid, req.session.x, identity.sid, identity.subject, identity.issued);
  }
  allowed(userid, x) {
    const subject = oidcSubject(userid);
    return subject === null || (canonicalAnchor(subject) && reference(x, 128) && this.state.allowed(userid, x));
  }
  sessionIdentity(session) {
    if (typeof session?.userid === "string") return { userid: session.userid, x: session.x };
    const relay = typeof session?.z === "string" && session.z.match(/^(user\/[^/]*\/~oidc:[^/]+)\/(.+)$/);
    return relay ? { userid: relay[1], x: relay[2] } : { userid: null, x: null };
  }
  sessionAllowed(session) {
    const identity = this.sessionIdentity(session);
    return this.allowed(identity.userid, identity.x);
  }
  trackSession(ws, req) {
    const identity = this.sessionIdentity(req.session);
    return this.track(ws, identity.userid, identity.x);
  }
  health(req, res) {
    if (!["127.0.0.1", "::1", "::ffff:127.0.0.1"].includes(req.socket.remoteAddress)) { res.sendStatus(404); return; }
    try { this.state.checkDisk(); res.sendStatus(this.keys && this.endSession ? 200 : 503); }
    catch { res.sendStatus(503); }
  }
  cookieAllowed(cookie) {
    for (const key of ["userid", "ruserid"]) if (typeof cookie[key] === "string" && !this.allowed(cookie[key], cookie.x)) return false;
    // Native guest shares are independent capabilities. A directory policy
    // cutoff invalidates old shares; an ordinary session logout keeps them.
    if (cookie.pid && typeof cookie.uid === "string") {
      const subject = oidcSubject(cookie.uid);
      if (subject !== null && (!canonicalAnchor(subject) || !this.state.subjectCookieAllowed(subject, cookie.time / 1000))) return false;
    }
    return true;
  }
  track(ws, userid, x, cookie) {
    let record;
    const subject = oidcSubject(userid);
    if (subject !== null) {
      if (!this.allowed(userid, x)) { ws.terminate(); return false; }
      record = { userid, x };
    } else if (cookie?.pid && oidcSubject(cookie.uid) !== null) {
      if (!this.cookieAllowed(cookie)) { ws.terminate(); return false; }
      record = { subject: oidcSubject(cookie.uid), created: cookie.time / 1000 };
    }
    if (record) { this.sockets.set(ws, record); ws.once("close", () => this.sockets.delete(ws)); }
    return true;
  }
  trackCookie(ws, cookie) {
    return this.track(ws, cookie.userid || cookie.ruserid, cookie.x, cookie);
  }
  async closeDenied() {
    const closing = [];
    for (const [ws, record] of this.sockets) {
      let allowed = false;
      try { allowed = record.userid ? this.allowed(record.userid, record.x) : this.state.subjectCookieAllowed(record.subject, record.created); } catch {}
      if (allowed) continue;
      closing.push(new Promise((resolve, reject) => {
        if (ws.readyState === 3) { this.sockets.delete(ws); resolve(); return; }
        const timeout = setTimeout(() => reject(Error("OIDC connection did not close")), 5000);
        ws.once("close", () => { clearTimeout(timeout); resolve(); });
        try { ws.terminate(); } catch { clearTimeout(timeout); reject(Error("OIDC connection could not close")); }
      }));
    }
    await Promise.all(closing);
  }
  publicRequest(req) {
    return req.secure === true && req.headers.host === new URL(this.origin).host;
  }
  async backchannel(req, res) {
    privateHeaders(res);
    if (!this.publicRequest(req)) { res.sendStatus(403); return; }
    if (!this.keys) { res.sendStatus(503); return; }
    let event;
    try { event = await verifyLogout(req.body?.logout_token, { issuer: this.issuer, client: this.client, caep: this.caep, keys: this.keys, now: this.now() }); }
    catch { res.sendStatus(401); return; }
    try {
      this.state.revoke(event.jti, event.sid, event.subject, event.cutoff);
      await this.closeDenied();
      res.sendStatus(204);
    } catch { res.sendStatus(503); }
  }
  async logout(req, res) {
    privateHeaders(res);
    if (!this.publicRequest(req)) { res.sendStatus(403); return; }
    try {
      if (!this.endSession || !this.allowed(req.session.userid, req.session.x)) throw Error();
      const state = random(), browser = random(), nonce = random();
      const key = this.state.logout(req.session.userid, req.session.x, ref("browser", nonce, browser), state);
      if (!key) throw Error();
      req.session = { anasOIDCLogout: { key, nonce } };
      setFlowCookie(res, browser, 300);
      await this.closeDenied();
      const url = new URL(this.endSession);
      url.searchParams.set("client_id", this.client);
      url.searchParams.set("post_logout_redirect_uri", this.origin + callbackPath);
      url.searchParams.set("state", state);
      res.redirect(303, url.href);
    } catch { res.sendStatus(503); }
  }
  callback(req, res) {
    privateHeaders(res);
    if (!this.publicRequest(req)) { res.sendStatus(403); return; }
    // A delayed callback must never destroy a newer authenticated session.
    if (req.session?.userid) { res.sendStatus(409); return; }
    const flow = req.session?.anasOIDCLogout, browser = flowCookie(req);
    if (!flow || !reference(flow.nonce, 128) || !browser || !reference(req.query.state, 128)) { res.sendStatus(403); return; }
    try {
      if (!this.state.consume(flow.key, ref("browser", flow.nonce, browser), req.query.state)) { res.sendStatus(403); return; }
      req.session = {};
      setFlowCookie(res, "", 0);
      res.redirect(303, "/login");
    } catch { res.sendStatus(503); }
  }
}

function createNativeSession(parent) {
  const issuer = process.env.MESHCENTRAL_OIDC_ISSUER_URL, client = process.env.MESHCENTRAL_OIDC_CLIENT_ID;
  if (!issuer || !client) throw Error("OIDC binding is missing");
  const directory = path.join(parent.datapath, "anas-oidc");
  fs.mkdirSync(directory, { mode: 0o700, recursive: true });
  const info = fs.lstatSync(directory);
  if (!info.isDirectory() || info.isSymbolicLink() || (info.mode & 0o077) || info.uid !== process.getuid()) throw Error("OIDC private directory is invalid");
  return new OIDCSession({ issuer, client, origin: process.env.MESHCENTRAL_DOMAIN_FULL,
    anchorAttribute: process.env.SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE,
    caep: process.env.ANAS_IAM_BINDING__MESHCENTRAL__OIDC_CAEP_EVENTS === "session-revoked",
    state: new OIDCState(path.join(directory, ref("issuer-client", issuer, client) + ".json"), issuer, client) });
}

module.exports = { OIDCSession, createNativeSession, oidcSubject, callbackPath, backchannelPath, browserCookie };
