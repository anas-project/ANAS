#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-094
"""Observe actual Roundcube-upload bytes in the formal persistent temp bind.

Read-only toward application files. The synthetic bytes must have been created
by the browser's real multipart upload, not by this helper.
"""
import argparse
import base64
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import stat

def main():
    os.umask(0o077)
    p=argparse.ArgumentParser(description=__doc__)
    for name in ['fixture','helper','browser-upload','output']:
        p.add_argument('--'+name,type=Path,required=True)
    p.add_argument('--helper-sha256',required=True)
    p.add_argument('--after-removal',action='store_true')
    a=p.parse_args()
    assert a.helper.is_absolute() and not a.helper.is_symlink()
    assert hashlib.sha256(a.helper.read_bytes()).hexdigest()==a.helper_sha256
    spec=importlib.util.spec_from_file_location('temp_owned_replay',a.helper)
    h=importlib.util.module_from_spec(spec);spec.loader.exec_module(h)
    result={'schema':'anas.mail-temp-attachment-storage/v1','test_case':'MAILMOD-T-094','success':False,
            'credential_values_or_hashes_emitted':False,'application_file_writes':False,'after_removal':a.after_removal,
            'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),'helper_sha256':a.helper_sha256}
    f=None
    try:
        config=h.read_private(a.fixture);f=h.Fixture(config,a.output)
        h.no_symlinks(a.browser_upload);h.require(a.browser_upload.is_relative_to(f.scope),'upload proof outside owned guest scope')
        upload=h.read_private(a.browser_upload)
        h.require(upload['schema']=='anas.mail-temp-upload-private/v1' and upload['actual_browser_upload_succeeded'] is True
                  and upload['upload_status']==200 and upload['webmail_origin']=='https://webmail.nan.hlong.wang:10000','actual browser upload proof differs')
        h.require(re.fullmatch(r'anas-r028-temp-[a-f0-9]{24}\.txt',upload['filename']),'synthetic upload filename differs')
        h.uuid(upload['mailbox_id'])
        raw=base64.b64decode(upload['payload_base64'],validate=True)
        h.require(64<=len(raw)<=16384 and len(raw)==upload['payload_bytes'] and hashlib.sha256(raw).hexdigest()==upload['payload_sha256'],'synthetic upload bytes differ')
        item=f.inspect('mail_webmail');h.require(item['State']['Running'] and item['State'].get('Health',{}).get('Status')=='healthy','actual Roundcube unhealthy')
        mounts=[m for m in item['Mounts'] if m.get('Destination')=='/tmp/roundcube-temp']
        h.require(len(mounts)==1 and mounts[0]['Type']=='bind' and mounts[0]['RW'] is True,'Roundcube temp is not a writable persistent bind')
        root=Path(mounts[0]['Source']);h.no_symlinks(root)
        h.require(root==f.workspace/'data/mail/webmail-temp' and root.is_dir(),'actual temp path is outside Module DATA_PATH')
        found=[];checked=0
        for directory,dirs,files in os.walk(root,followlinks=False):
            for name in dirs:h.require(not (Path(directory)/name).is_symlink(),'unexpected symlink in real temp tree')
            for name in files:
                file=Path(directory)/name;info=file.lstat();checked+=1
                h.require(checked<=10000 and stat.S_ISREG(info.st_mode) and not stat.S_ISLNK(info.st_mode),'unbounded or nonregular temp tree')
                if info.st_size==len(raw) and file.read_bytes()==raw:
                    found.append({'relative':str(file.relative_to(root)),'bytes':len(raw),'sha256':hashlib.sha256(raw).hexdigest()})
        if not a.after_removal:h.require(len(found)==1,'actual uploaded bytes were not uniquely found in persistent temp bind')
        h.private_json(f.private/'observation.json',{'mount':mounts[0],'matching_files':found,'upload':upload,'checked_files':checked})
        result.update(success=True,actual_bind_is_Module_DATA_PATH=True,matching_files=len(found),
                      actual_uploaded_byte_count=len(raw),actual_byte_observation=not a.after_removal,
                      removal_observation='no matching file remains' if not found else 'matching file remains under managed persistent temp path')
        if not a.after_removal:
            h.private_json(f.output/'resume.json',{'schema':'anas.mail-temp-observed/v1','payload_sha256':upload['payload_sha256'],'actual_bound_bytes_observed':True})
    except BaseException as error:
        result['failure']={'type':type(error).__name__}
        if f is not None:h.private_json(f.private/'failure.json',{'message':str(error)})
    finally:
        if f is not None:h.private_json(f.output/'result.json',result)
        print(json.dumps(result),flush=True)
    return 0 if result['success'] else 1

if __name__=='__main__':raise SystemExit(main())
