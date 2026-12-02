"use strict";

const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");

const ref = (...parts) => crypto.createHash("sha256").update(parts.join("\0")).digest("hex");
const hash = value => typeof value === "string" && /^[a-f0-9]{64}$/.test(value);
const positive = value => typeof value === "number" && Number.isFinite(value) && value > 0;
const reference = (value, max) => typeof value === "string" && value.length > 0 && value.length <= max && !/[\0\r\n]/.test(value);
const lifetime = 4 * 3600; // Covers the native two-hour cookie and four-hour relay cookie.

class OIDCState {
  constructor(file, issuer, client, now = () => Date.now() / 1000) {
    this.file = file;
    this.now = now;
    this.namespace = ref("issuer-client", issuer, client);
    this.failed = false;
    this.doc = { version: 1, namespace: this.namespace, sessions: {}, sids: {}, cutoffs: {}, seen: {}, flows: {} };
    this.identity = null;
    let existed = false;
    try {
      const info = fs.lstatSync(file);
      existed = true;
      if (!info.isFile() || (info.mode & 0o077) || info.size > 16 * 1024 * 1024) throw Error();
      const fd = fs.openSync(file, fs.constants.O_RDONLY | fs.constants.O_NOFOLLOW);
      try {
        const opened = fs.fstatSync(fd);
        if (opened.ino !== info.ino || opened.dev !== info.dev || opened.size !== info.size) throw Error();
        const bytes = fs.readFileSync(fd);
        if (bytes.length > 16 * 1024 * 1024) throw Error();
        const doc = JSON.parse(bytes.toString("utf8"));
        this.validate(doc);
        this.doc = doc;
      } finally { fs.closeSync(fd); }
      this.identity = this.diskIdentity(info);
    } catch (error) {
      if (existed || error.code !== "ENOENT") throw Error("OIDC private state is invalid");
    }
  }

  diskIdentity(info) { return [info.dev, info.ino, info.size, info.mtimeMs].join(":"); }
  checkDisk() {
    if (this.failed) throw Error("OIDC private state is unavailable");
    try {
      const info = fs.lstatSync(this.file);
      if (!info.isFile() || (info.mode & 0o077) || this.diskIdentity(info) !== this.identity) throw Error();
    } catch (error) {
      if (error.code === "ENOENT" && this.identity === null) return;
      this.failed = true;
      throw Error("OIDC private state changed");
    }
  }

  validate(doc) {
    if (!doc || doc.version !== 1 || doc.namespace !== this.namespace || Object.keys(doc).sort().join() !== "cutoffs,flows,namespace,seen,sessions,sids,version") throw Error();
    let count = 0;
    for (const name of ["sessions", "sids", "cutoffs", "seen", "flows"]) {
      const entries = doc[name];
      if (!entries || typeof entries !== "object" || Array.isArray(entries)) throw Error();
      count += Object.keys(entries).length;
      for (const [key, value] of Object.entries(entries)) {
        if (!hash(key)) throw Error();
        if (["sids", "cutoffs", "seen"].includes(name)) { if (!positive(value)) throw Error(); }
        else if (name === "sessions") {
          if (!value || !hash(value.sid) || !hash(value.subject) || !positive(value.issued) || !positive(value.expires) || Object.keys(value).sort().join() !== "expires,issued,sid,subject") throw Error();
        } else if (!value || !hash(value.browser) || !hash(value.state) || !positive(value.expires) || Object.keys(value).sort().join() !== "browser,expires,state") throw Error();
      }
    }
    if (count > 100000) throw Error();
  }

  mutate(change) {
    this.checkDisk();
    const next = JSON.parse(JSON.stringify(this.doc)), now = this.now();
    for (const name of ["sids", "seen"]) for (const [key, until] of Object.entries(next[name])) if (until <= now) delete next[name][key];
    for (const name of ["sessions", "flows"]) for (const [key, value] of Object.entries(next[name])) if (value.expires <= now) delete next[name][key];
    const result = change(next, now);
    this.validate(next);
    const bytes = Buffer.from(JSON.stringify(next));
    if (bytes.length > 16 * 1024 * 1024) throw Error("OIDC private state capacity exceeded");
    const temporary = this.file + "." + crypto.randomBytes(12).toString("hex");
    let fd;
    try {
      fd = fs.openSync(temporary, fs.constants.O_WRONLY | fs.constants.O_CREAT | fs.constants.O_EXCL, 0o600);
      fs.writeFileSync(fd, bytes); fs.fsyncSync(fd); fs.closeSync(fd); fd = undefined;
      fs.renameSync(temporary, this.file);
      const directory = fs.openSync(path.dirname(this.file), fs.constants.O_RDONLY);
      try { fs.fsyncSync(directory); } finally { fs.closeSync(directory); }
      this.identity = this.diskIdentity(fs.lstatSync(this.file));
      this.doc = next;
    } catch {
      this.failed = true;
      if (fd !== undefined) try { fs.closeSync(fd); } catch {}
      try { fs.unlinkSync(temporary); } catch {}
      throw Error("OIDC private state write failed");
    }
    return result;
  }

  key(userid, x) { return ref("native", userid, x); }
  isAllowed(doc, session, now) {
    return Boolean(session && session.expires > now && !(doc.sids[ref("subject-sid", session.subject, session.sid)] > now) && !(doc.sids[ref("sid-only", session.sid)] > now)
      && !(doc.cutoffs[session.subject] >= session.issued));
  }
  allowed(userid, x) { this.checkDisk(); return this.isAllowed(this.doc, this.doc.sessions[this.key(userid, x)], this.now()); }
  grant(userid, x, sid, subject, issued) {
    if (!reference(userid, 1024) || !reference(x, 128) || !reference(sid, 1024) || !reference(subject, 512) || !positive(issued) || issued > this.now() + 30) throw Error("OIDC native grant is invalid");
    return this.mutate((doc, now) => {
      const session = { sid: ref("sid", sid), subject: ref("subject", subject), issued, expires: now + lifetime };
      if (!this.isAllowed(doc, session, now)) return false;
      doc.sessions[this.key(userid, x)] = session;
      return true;
    });
  }
  revoke(jti, sid, subject, cutoff = 0) {
    if (!reference(jti, 256) || (subject !== "" && !reference(subject, 512)) || (cutoff ? !reference(subject, 512) || !positive(cutoff) : !reference(sid, 1024))) throw Error("OIDC revocation is invalid");
    return this.mutate((doc, now) => {
      const key = ref("jti", jti);
      if (doc.seen[key] > now) return;
      if (cutoff) doc.cutoffs[ref("subject", subject)] = Math.max(doc.cutoffs[ref("subject", subject)] || 0, cutoff);
      else doc.sids[subject ? ref("subject-sid", ref("subject", subject), ref("sid", sid)) : ref("sid-only", ref("sid", sid))] = now + lifetime;
      doc.seen[key] = now + 180;
    });
  }
  subjectCookieAllowed(subject, created) {
    this.checkDisk();
    const cutoff = this.doc.cutoffs[ref("subject", subject)];
    return !cutoff || (positive(created) && created > cutoff);
  }
  logout(userid, x, browser, state) {
    if (!reference(browser, 128) || !reference(state, 128)) throw Error("OIDC logout flow is invalid");
    return this.mutate((doc, now) => {
      const key = this.key(userid, x), session = doc.sessions[key];
      if (!this.isAllowed(doc, session, now)) return false;
      doc.sids[ref("subject-sid", session.subject, session.sid)] = now + lifetime;
      doc.flows[key] = { browser: ref("browser", browser), state: ref("state", state), expires: now + 300 };
      return key;
    });
  }
  consume(key, browser, state) {
    if (!hash(key) || !reference(browser, 128) || !reference(state, 128)) return false;
    return this.mutate((doc, now) => {
      const flow = doc.flows[key];
      if (!flow || flow.expires <= now || flow.browser !== ref("browser", browser) || flow.state !== ref("state", state)) return false;
      delete doc.flows[key];
      return true;
    });
  }
}

module.exports = { OIDCState, ref };
