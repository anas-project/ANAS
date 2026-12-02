from pathlib import Path
import os,sys,tarfile,stat
assert os.geteuid()==0 and Path('/var/lib/cloud/data/instance-id').read_text().strip()==C['vm_id']
root=Path(C['inputs'])/'cleanup-btrfs-evidence';assert root.resolve()==root and root.is_dir()
with tarfile.open(fileobj=sys.stdout.buffer,mode='w|gz') as archive:
 for p in [root,*sorted(root.rglob('*'))]:
  assert p.resolve()==p and not p.is_symlink();s=p.lstat();assert stat.S_ISDIR(s.st_mode) or stat.S_ISREG(s.st_mode)
  archive.add(p,arcname=p.relative_to('/').as_posix(),recursive=False)
