// TEST_CASES: LLNG-READY-T-013
"use strict";

const assert = require("node:assert/strict");
const test = require("node:test");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { OIDCState } = require("./oidc-state.js");

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "anas-mesh-oidc-"));
  fs.chmodSync(dir, 0o700);
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, "state.json"), clock = { now: 1000 };
  const reopen = () => new OIDCState(file, "https://iam.example.invalid/", "meshcentral", () => clock.now);
  return { dir, file, clock, reopen, state: reopen() };
}

test("native session and subject bindings isolate revocation across a restart", t => {
  const f = fixture(t), s = f.state;
  for (const [uid, x, sid, sub] of [["alice", "first", "sid-a", "subject-a"], ["alice", "peer", "sid-b", "subject-a"], ["bob", "first", "sid-a", "subject-b"]]) assert.equal(s.grant(uid, x, sid, sub, 990), true);
  s.revoke("event-a", "sid-a", "subject-a");
  const restarted = f.reopen();
  assert.equal(restarted.allowed("alice", "first"), false);
  assert.equal(restarted.allowed("alice", "peer"), true);
  assert.equal(restarted.allowed("bob", "first"), true);
  assert.equal(restarted.allowed("alice", "unknown-native-cookie"), false);
  restarted.revoke("event-a", "sid-a", "subject-a");
  restarted.revoke("sid-only-event", "sid-a", "");
  assert.equal(restarted.allowed("bob", "first"), false);
  assert.equal(fs.statSync(f.file).mode & 0o777, 0o600);
  const stored = fs.readFileSync(f.file, "utf8");
  assert.doesNotMatch(stored, /alice|bob|sid-a|subject-a|event-a/);
});

test("policy retry retains its original fractional cutoff and allows a new grant", t => {
  const f = fixture(t), s = f.state;
  s.grant("alice", "old", "old-sid", "subject-a", 990);
  s.grant("bob", "peer", "peer-sid", "subject-b", 990);
  s.revoke("policy-1", "", "subject-a", 995.25);
  assert.equal(s.allowed("alice", "old"), false);
  assert.equal(s.subjectCookieAllowed("subject-a", 995), false);
  assert.equal(s.subjectCookieAllowed("subject-a", 996), true);
  assert.equal(s.allowed("bob", "peer"), true);
  assert.equal(s.grant("alice", "new", "new-sid", "subject-a", 999), true);
  f.clock.now = 1100;
  const restarted = f.reopen();
  restarted.revoke("policy-new-jti", "", "subject-a", 995.25);
  assert.equal(restarted.allowed("alice", "new"), true);
  assert.equal(restarted.allowed("alice", "old"), false);
  assert.equal(restarted.grant("alice", "old-token-replay", "old-sid", "subject-a", 990), false);
});

test("logout commits before flow creation and consumes the browser-bound state once", t => {
  const f = fixture(t), s = f.state;
  s.grant("alice", "first", "sid-a", "subject-a", 990);
  s.grant("alice", "peer", "sid-b", "subject-a", 990);
  const key = s.logout("alice", "first", "browser-a", "state-a");
  assert.equal(s.allowed("alice", "first"), false);
  assert.equal(s.allowed("alice", "peer"), true);
  assert.equal(s.consume(key, "foreign-browser", "state-a"), false);
  assert.equal(s.consume(key, "browser-a", "wrong-state"), false);
  const restarted = f.reopen();
  assert.equal(restarted.consume(key, "browser-a", "state-a"), true);
  assert.equal(restarted.consume(key, "browser-a", "state-a"), false);
  restarted.grant("alice", "new", "new-sid", "subject-a", 999);
  assert.equal(restarted.allowed("alice", "new"), true);
  assert.equal(restarted.consume(key, "browser-a", "state-a"), false);
  assert.equal(restarted.allowed("alice", "new"), true);
});

test("expired callback state cannot be consumed", t => {
  const f = fixture(t), s = f.state;
  s.grant("alice", "first", "sid-a", "subject-a", 990);
  const key = s.logout("alice", "first", "browser", "state");
  f.clock.now += 300;
  assert.equal(s.consume(key, "browser", "state"), false);
});

test("write failure does not acknowledge or publish a revocation and fails closed", t => {
  const f = fixture(t), s = f.state;
  s.grant("alice", "first", "sid-a", "subject-a", 990);
  const previous = fs.readFileSync(f.file), rename = fs.renameSync;
  fs.renameSync = () => { throw Error("injected rename failure"); };
  try { assert.throws(() => s.revoke("event-a", "sid-a", "subject-a"), /write failed/); }
  finally { fs.renameSync = rename; }
  assert.deepEqual(fs.readFileSync(f.file), previous);
  assert.throws(() => s.allowed("alice", "first"), /unavailable/);
  const restarted = f.reopen();
  restarted.revoke("event-a", "sid-a", "subject-a");
  assert.equal(restarted.allowed("alice", "first"), false);
});

test("corruption, wrong namespace and external replacement fail closed", t => {
  const f = fixture(t), s = f.state;
  s.grant("alice", "first", "sid-a", "subject-a", 990);
  assert.throws(() => new OIDCState(f.file, "https://other.example.invalid", "meshcentral"), /invalid/);
  fs.renameSync(f.file, f.file + ".saved");
  fs.writeFileSync(f.file, "{}", { mode: 0o600 });
  assert.throws(() => s.allowed("alice", "first"), /changed/);
  assert.throws(() => f.reopen(), /invalid/);
});
