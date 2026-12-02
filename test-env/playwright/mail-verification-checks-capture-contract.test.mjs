// TEST_CASES: MAILMOD-T-122
// New precise actual Mail-only capture wire; local private-file fixture only.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import {captured} from './mail-verification-checks-actual-observe.mjs';

test('T122 actual Mail-only capture has three origins and bound role/source',async t=>{
  const tmp=await fs.realpath(await fs.mkdtemp(path.join(os.tmpdir(),'t122-capture-wire-')));
  try{
    await fs.mkdir(path.join(tmp,'private'),{mode:0o700});
    const file=path.join(tmp,'private','browser.json'),proofFile=path.join(tmp,'result.json');
    const capturedAt=Date.now(),sourceSHA='9'.repeat(64);
    const make=()=>({value:{schema:'anas.mail-outbound-delivery-role-private/v1',provider:'llng',role:'admin',
      captured_at:new Date(capturedAt).toISOString(),origins:{mail:'https://mail.nan.hlong.wang:10000',
      portal:'https://portal.nan.hlong.wang:10000',iam:'https://auth.nan.hlong.wang:10000'}},
      proof:{schema:'anas.mail-outbound-delivery-role-capture/v1',role:'admin',script_sha256:sourceSHA,
      success:true,actual_role_and_current_person_verified:true,only_actual_Mail_session_cookie_retained:true,
      native_or_Roundcube_capture:false,checks:['actual_Mail_session_and_role_capability_without_native_or_Roundcube']}});
    async function check(change=()=>{},when=capturedAt){
      const fixture=make();change(fixture);const raw=Buffer.from(JSON.stringify(fixture.value));
      await fs.writeFile(file,raw,{mode:0o600});await fs.writeFile(proofFile,JSON.stringify(fixture.proof),{mode:0o600});
      return captured({path:file,bytes:raw.length,sha256:crypto.createHash('sha256').update(raw).digest('hex')},'admin',sourceSHA,when);
    }
    await t.test('actual three-origin artifact accepted without fabricated webmail',async()=>{
      const value=await check();assert.deepEqual(Object.keys(value.origins).sort(),['iam','mail','portal']);
    });
    for(const [name,change]of [
      ['wrong result role',x=>x.proof.role='owner'],['wrong capture source',x=>x.proof.script_sha256='8'.repeat(64)],
      ['extra webmail is a different artifact',x=>x.value.origins.webmail='https://webmail.nan.hlong.wang:10000'],
      ['changed Mail target',x=>x.value.origins.mail='https://mail.example.invalid:10000'],
    ])await t.test(name,async()=>assert.rejects(check(change)));
    await t.test('exact original240 freshness expires without renewal',async()=>{
      await check(()=>{},capturedAt+239999);await assert.rejects(check(()=>{},capturedAt+240000));
    });
  }finally{await fs.rm(tmp,{recursive:true,force:true});}
});
