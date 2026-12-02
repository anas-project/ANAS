#!/usr/bin/env python3
"""Read-only artifact mirror inside the disposable, networkless build VM."""
# TEST_CASES: FILEACCESS-T-028
from pathlib import Path
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import hashlib
import json
import os
import re
import sys
from urllib.parse import unquote, urlsplit

ROOT = Path("/fixture/release-input/assets")


def verify_inputs(root):
    """Reject an incomplete offline input before starting a costly build."""
    root = root.resolve()
    records = json.loads((root / "manifest.json").read_text())
    seen = set()
    for item in records:
        relative = Path(item["file"])
        file = root / relative
        if (relative.is_absolute() or ".." in relative.parts or str(relative) in seen or
                file.is_symlink() or not file.resolve().is_relative_to(root) or not file.is_file()):
            raise ValueError("invalid build input path")
        with file.open("rb") as stream:
            if hashlib.file_digest(stream, "sha256").hexdigest() != item["sha256"]:
                raise ValueError("build input digest mismatch")
        seen.add(str(relative))
    if not {"context/Dockerfile", "shared/go.mod", "shared/go.sum"} <= seen:
        raise ValueError("missing Dockerfile or Go module identity")
    zips = [name for name in seen if name.startswith("assets/goproxy/") and name.endswith(".zip")]
    if not zips or any(name[:-4] + suffix not in seen for name in zips for suffix in (".mod", ".info")):
        raise ValueError("offline Go proxy is empty or missing module metadata")
    # go build still checks the complete dependency graph and go.sum. This
    # preflight detects empty/incomplete staging, not an alternative resolver.


def locate(url):
    path = unquote(urlsplit(url).path)
    if path == "/v2/":
        return None, "application/json"
    if path.startswith("/v2/"):
        match = re.fullmatch(r"/v2/(library/(?:ubuntu|golang))/(manifests|blobs)/([^/]+)", path)
        if not match:
            raise ValueError("unknown registry object")
        relative = "registry/" + "/".join(match.groups())
    else:
        relative = path.removeprefix("/")
        # The same original signed Ubuntu metadata is served under either
        # official path suffix; package and by-hash URLs remain unchanged.
        relative = re.sub(r"^(apt/(?:arm64|amd64))/(?:ubuntu|ubuntu-ports)/", r"\1/", relative)
    file = (ROOT / relative).resolve()
    if "/manifests/" in relative and re.fullmatch(r"sha256:[a-f0-9]{64}", file.name) and not file.exists() and file.parent.is_relative_to(ROOT) and file.parent.is_dir():
        # OCI clients resolve a tag then fetch the same index by digest. The
        # bundle stores the official bytes once; never fabricate a new index.
        for candidate in file.parent.iterdir():
            if candidate.is_file() and not candidate.is_symlink() and candidate.stat().st_size <= 1 << 20:
                if "sha256:" + hashlib.sha256(candidate.read_bytes()).hexdigest() == file.name:
                    file = candidate
                    break
    if not file.is_relative_to(ROOT) or not file.is_file():
        raise ValueError("unknown artifact")
    kind = "application/octet-stream"
    if "/manifests/" in relative:
        kind = json.loads(file.read_text())["mediaType"]
    return file, kind


class Handler(BaseHTTPRequestHandler):
    def do_HEAD(self):
        self.serve(False)

    def do_GET(self):
        self.serve(True)

    def serve(self, body):
        try:
            file, kind = locate(self.path)
        except (ValueError, KeyError):
            self.send_error(404)
            return
        if file is None:
            self.send_response(200)
            self.send_header("Docker-Distribution-Api-Version", "registry/2.0")
            self.send_header("Content-Length", "2")
            self.end_headers()
            if body:
                self.wfile.write(b"{}")
            return
        size = file.stat().st_size
        start, end = 0, size - 1
        request = self.headers.get("Range")
        if request:
            match = re.fullmatch(r"bytes=(\d+)-(\d*)", request)
            if not match:
                self.send_error(416)
                return
            start = int(match[1])
            end = min(int(match[2]), end) if match[2] else end
            if not 0 <= start <= end < size:
                self.send_error(416)
                return
        self.send_response(206 if request else 200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(end - start + 1))
        self.send_header("Accept-Ranges", "bytes")
        if "/manifests/" in str(file):
            self.send_header("Docker-Content-Digest", "sha256:" + hashlib.sha256(file.read_bytes()).hexdigest())
        if request:
            self.send_header("Content-Range", f"bytes {start}-{end}/{size}")
        self.end_headers()
        if body:
            with file.open("rb") as source:
                source.seek(start)
                remaining = end - start + 1
                while remaining:
                    chunk = source.read(min(remaining, 1 << 20))
                    if not chunk:
                        raise OSError("artifact changed")
                    self.wfile.write(chunk)
                    remaining -= len(chunk)


if __name__ == "__main__":
    if os.geteuid() != 0 or Path("/run/anas-fileaccess-install/marker").read_text() != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n":
        raise SystemExit("not the isolated fixture")
    if sys.argv[1:] == ["--verify-inputs"]:
        verify_inputs(ROOT.parent)
    elif not sys.argv[1:]:
        ThreadingHTTPServer(("127.0.0.1", 18082), Handler).serve_forever()
    else:
        raise SystemExit("unsupported fixture operation")
