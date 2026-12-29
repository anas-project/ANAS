#!/usr/bin/env node
"use strict";

const fs = require("node:fs");
const path = require("node:path");
function replace(source, needle, replacement, expected = 1) {
  if (source.split(needle).length - 1 !== expected) throw Error("MeshCentral OIDC source anchor changed; review the pinned upstream source");
  return source.split(needle).join(replacement);
}
// MeshCentral restarts its server process inside the container, bypassing
// wait-for-oidc.js. Upstream then disables OIDC permanently after three failed
// discoveries. Exit instead so its own launcher keeps retrying every 5 seconds.
function exitOnDiscoveryFailure(web) {
  return replace(web, "                        parent.addServerWarning(`OIDC: Discovery failed. OIDC has been disabled for this domain. Error: ${err.message}`);\n                        return authStrategyFlags;",
    "                        console.log(`OIDC: Discovery failed after ${maxAttempts} attempts. Restarting MeshCentral to retry. Error: ${err.message}`);\n                        process.exit(1);");
}
function patchSources(input) {
  const files = Object.fromEntries(Object.entries(input).map(([k, v]) => [k, v.replace(/\r\n/g, "\n")]));
  if (Object.values(files).some(v => v.includes("// ANAS native OIDC sessions"))) throw Error("MeshCentral native OIDC patch already applied");
  let web = files["webserver.js"];
  const initialize = "    obj.destroyedSessions = {};                 // userid/req.session.x --> destroyed session time";
  web = replace(web, initialize, initialize + `
    // ANAS native OIDC sessions: retain native identities and transports.
    obj.anasOIDC = require('./anas-oidc/oidc-session').createNativeSession(parent);
    obj.app.post('/anas-oidc/backchannel-logout', obj.bodyParser.urlencoded({ extended: false, limit: '32kb', parameterLimit: 8 }), function (req, res) { obj.anasOIDC.backchannel(req, res); });
    obj.app.get('/anas-oidc/health', function (req, res) { obj.anasOIDC.health(req, res); });`);
  web = replace(web, "            secure: (obj.args.tlsoffload == null),", "            secure: true, // ANAS public TLS, including the exact trusted offload peer.");
  const cookieSession = "        obj.app.use(require('cookie-session')(sessionOptions));";
  web = replace(web, cookieSession, cookieSession + `
        obj.app.get('/anas-oidc/logout-callback', function (req, res) { obj.anasOIDC.callback(req, res); });
        obj.app.use(function (req, res, next) {
            try { if (!obj.anasOIDC.sessionAllowed(req.session)) { req.session = {}; } }
            catch { req.session = {}; res.sendStatus(503); return; }
            next();
        });`);
  const wildcard = "        obj.app.ws('/*', function (ws, req, next) {";
  web = replace(web, wildcard, wildcard + `
            try { if (!obj.anasOIDC.trackSession(ws, req)) return; }
            catch { ws.terminate(); return; }`);
  const logout = "        // Destroy the user's session to log them out will be re-created next request";
  web = replace(web, logout, `        if (require('./anas-oidc/oidc-session').oidcSubject(req.session.userid) !== null) { obj.anasOIDC.logout(req, res); return; }
` + logout);
  web = replace(web, "            strategy.obj.client = client", "            strategy.obj.client = client\n            await obj.anasOIDC.configure(strategy.issuer);");
  web = exitOnDiscoveryFailure(web);
  const identity = "                user.emailVerified = profile && profile.email_verified ? profile.email_verified : obj.common.validateEmail(user.email);";
  web = replace(web, identity, `                try {
                    const identity = obj.anasOIDC.identity(tokenset, profile);
                    if (user.sid !== '~oidc:' + identity.subject) throw new Error();
                    Object.defineProperty(user, 'anasOIDCIdentity', { value: identity });
                } catch { return done(new Error('OIDC verified identity is invalid')); }
` + identity);
  const start = web.indexOf("    function handleStrategyLogin(req, res) {"), end = web.indexOf("    function handleRootRequest", start);
  if (start < 0 || end < start) throw Error("MeshCentral strategy login scope changed");
  let login = web.slice(start, end);
  const newGrant = (indent) => `${indent}req.session.userid = userid;
${indent}delete req.session.x;
${indent}setSessionRandom(req);
${indent}try { if (!obj.anasOIDC.grant(req, userid)) throw new Error(); }
${indent}catch { req.session = {}; res.sendStatus(503); return; }`;
  for (const indent of ["                    ", "                "]) login = replace(login, `${indent}req.session.userid = userid;\n${indent}setSessionRandom(req);`, newGrant(indent));
  web = web.slice(0, start) + login + web.slice(end);
  const wsAuth = "    function PerformWSSessionAuth(ws, req, noAuthOk, func) {";
  web = replace(web, wsAuth, wsAuth + `
        const nativeAuthenticated = func;
        func = function (socket, request, domain, user, cookie, authData) {
            const userid = user?._id || cookie?.userid || cookie?.ruserid || request.session?.userid;
            const x = cookie?.x || request.session?.x;
            try { if (!obj.anasOIDC.track(socket, userid, x, cookie)) return; }
            catch { socket.terminate(); return; }
            request.anasOIDCX = x;
            nativeAuthenticated(socket, request, domain, user, cookie, authData);
        };`);
  // These normal control/relay credentials are issued from the authenticated
  // request. Two-factor recovery cookies intentionally remain separate.
  for (const [needle, replacement, count] of [
    ["{ userid: dbGetFunc.user._id, domainid: domain.id, ip: req.clientIp }", "{ userid: dbGetFunc.user._id, x: req.session.x, domainid: domain.id, ip: req.clientIp }", 1],
    ["{ userid: user._id, domainid: domain.id, ip: req.clientIp }", "{ userid: user._id, x: req.session.x, domainid: domain.id, ip: req.clientIp }", 1],
    ["{ ruserid: user._id, domainid: domain.id }", "{ ruserid: user._id, x: req.session.x, domainid: domain.id }", 1],
    ["{ userid: user._id, domainid: user.domain, nodeid: node._id, tcpport: port }", "{ userid: user._id, x: req.session.x, domainid: user.domain, nodeid: node._id, tcpport: port }", 1],
  ]) web = replace(web, needle, replacement, count);
  files["webserver.js"] = web;
  let core = files["meshcentral.js"];
  const decoded = "        if ((r != null) && (typeof r.once == 'string') && (r.once.length > 0)) {";
  core = replace(core, decoded, `        // ANAS native OIDC sessions: validate after native decryption.
        if ((r != null) && (key === obj.loginCookieEncryptionKey) && obj.webserver?.anasOIDC) {
            try { if (!obj.webserver.anasOIDC.cookieAllowed(r)) return null; } catch { return null; }
        }
` + decoded);
  files["meshcentral.js"] = core;
  let user = files["meshuser.js"];
  user = replace(user, "{ userid: user._id, domainid: domain.id, ip: req.clientIp }", "{ userid: user._id, x: req.session.x, domainid: domain.id, ip: req.clientIp }");
  user = replace(user, "var cookieContent = { userid: user._id, domainid: user.domain };", "var cookieContent = { userid: user._id, x: req.session.x, domainid: user.domain };");
  files["meshuser.js"] = user;
  let relay = files["meshrelay.js"];
  const relayDecoded = "        const rcookie = parent.parent.decodeCookie(obj.req.query.rauth, parent.parent.loginCookieEncryptionKey, 240); // Cookie with 4 hour timeout";
  relay = replace(relay, relayDecoded, relayDecoded + "\n        if (rcookie != null && parent.anasOIDC && !parent.anasOIDC.trackCookie(ws, rcookie)) return;");
  relay = replace(relay, "{ ruserid: user._id }", "{ ruserid: user._id, x: req.anasOIDCX || req.session?.x || cookie?.x }");
  files["meshrelay.js"] = relay;
  let apps = files["apprelays.js"];
  // Preserve x when a native relay creates a second encrypted credential.
  for (const [needle, count] of [["const cookieContent = { userid:", 10]]) {
    if (apps.split(needle).length - 1 !== count) throw Error("MeshCentral relay credential issuers changed");
  }
  apps = apps.replaceAll("const cookieContent = { userid:", "const cookieContent = { x: obj.cookie?.x || req.anasOIDCX || req.session?.x, userid:");
  const directDecode = "    obj.cookie = parent.parent.decodeCookie(req.query.auth, parent.parent.loginCookieEncryptionKey);";
  apps = replace(apps, directDecode, directDecode + "\n    if (obj.cookie != null && parent.anasOIDC && !parent.anasOIDC.trackCookie(ws, obj.cookie)) { obj.close(); return; }");
  const rdpDecode = "                        obj.cookie = parent.parent.decodeCookie(obj.infos.ip, parent.parent.loginCookieEncryptionKey);";
  apps = replace(apps, rdpDecode, rdpDecode + "\n                        if (obj.cookie != null && parent.anasOIDC && !parent.anasOIDC.trackCookie(ws, obj.cookie)) { obj.close(); return; }");
  files["apprelays.js"] = apps;
  return files;
}

function main() {
  const directory = process.argv[2];
  if (!directory) throw Error("usage: patch-native-oidc.js MESHCENTRAL_DIRECTORY");
  const names = ["webserver.js", "meshcentral.js", "meshuser.js", "meshrelay.js", "apprelays.js"];
  const result = patchSources(Object.fromEntries(names.map(name => [name, fs.readFileSync(path.join(directory, name), "utf8")])));
  for (const name of names) fs.writeFileSync(path.join(directory, name), result[name]);
}
if (require.main === module) { try { main(); } catch (error) { console.error(error.message); process.exit(1); } }
module.exports = { exitOnDiscoveryFailure, patchSources };
