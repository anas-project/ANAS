#!/usr/bin/env python3
# TEST_CASES: MAILMOD-T-007
"""Transparent fixture: inject fixed edits after the real Rspamd EOM verdict.

No mail or credentials are logged. Used only inside an explicitly disposable
DMS fixture, not a product endpoint or a replacement spam verdict.
"""
import socket
import struct
import sys
import threading

mode=sys.argv[1]
assert mode in ['modify','unsupported']

def read_exact(peer,size):
    data=bytearray()
    while len(data)<size:
        chunk=peer.recv(size-len(data))
        if not chunk:raise EOFError()
        data.extend(chunk)
    return bytes(data)

def read_frame(peer):
    header=read_exact(peer,4)
    size,=struct.unpack('!I',header)
    if not 1<=size<=1048576:raise ValueError('invalid frame size')
    raw=read_exact(peer,size)
    return raw[0:1],raw[1:]

def send(peer,tag,body):
    peer.sendall(struct.pack('!I',len(body)+1)+tag+body)

def session(client):
    with client,socket.create_connection(('127.0.0.1',11332),timeout=30) as server:
        client.settimeout(60);server.settimeout(60)
        state={'eom':False,'leading':False}
        def close():
            for peer in [client,server]:
                try:peer.shutdown(socket.SHUT_RDWR)
                except OSError:pass
        def replies():
            try:
                while True:
                    tag,body=read_frame(server)
                    if tag==b'O':
                        version,actions,flags=struct.unpack('!III',body)
                        state['leading']=bool(flags&(1<<20))
                        body=struct.pack('!III',version,actions|0x13,flags)
                    elif tag in [b'a',b'c'] and state['eom']:
                        def field(name,value,index=None):
                            if value and state['leading']:value=b' '+value
                            data=name+b'\0'+value+b'\0'
                            return data if index is None else struct.pack('!I',index)+data
                        if mode=='unsupported':
                            send(client,b'i',field(b'X-Unverified',b'unsupported index',1))
                        else:
                            send(client,b'm',field(b'X-Repeat',b'',1))
                            send(client,b'm',field(b'Subject',b'ANAS filter intake',0))
                            send(client,b'h',field(b'X-Proof-Filtered',b'yes'))
                            send(client,b'b',b'Complete replacement body\r\n')
                            send(client,b'b',b'.dot after filtering\r\n')
                    send(client,tag,body)
            except (OSError,EOFError,ValueError):
                close()
        worker=threading.Thread(target=replies,daemon=True);worker.start()
        try:
            while True:
                tag,body=read_frame(client)
                if tag==b'M':state['eom']=False
                if tag==b'E':state['eom']=True
                send(server,tag,body)
        except (OSError,EOFError,ValueError):
            close()
        worker.join(timeout=2)

listener=socket.socket();listener.bind(('127.0.0.1',0));listener.listen(8)
print(listener.getsockname()[1],flush=True)
while True:
    client,_=listener.accept()
    threading.Thread(target=session,args=(client,),daemon=True).start()
