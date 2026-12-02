#!/usr/bin/env python3
# TEST_CASES: FILEACCESS-T-028
"""Local-only tests of the offline artifact mirror; no VM or Docker endpoint."""
from pathlib import Path
import hashlib
import importlib.util
import json
import tempfile
import threading
import unittest
import urllib.error
import urllib.request

spec = importlib.util.spec_from_file_location("release_server", Path(__file__).with_name("release-server.py"))
mirror = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mirror)
driver_spec = importlib.util.spec_from_file_location("release_driver", Path(__file__).with_name("run_vm.py"))
driver = importlib.util.module_from_spec(driver_spec)
driver_spec.loader.exec_module(driver)


class OfflineMirrorTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.root = Path(self.temp.name).resolve()
        self.original = mirror.ROOT
        mirror.ROOT = self.root
        self.addCleanup(self.temp.cleanup)
        self.addCleanup(setattr, mirror, "ROOT", self.original)

    def file(self, name, body):
        target = self.root / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(body)
        return target

    def test_exact_manifest_and_mirror_paths(self):
        manifest = self.file("registry/library/ubuntu/manifests/resolute", json.dumps({"mediaType": "application/vnd.oci.image.index.v1+json"}).encode())
        self.assertEqual(mirror.locate("/v2/library/ubuntu/manifests/resolute"), (manifest, "application/vnd.oci.image.index.v1+json"))
        digest = hashlib.sha256(manifest.read_bytes()).hexdigest()
        self.assertEqual(mirror.locate("/v2/library/ubuntu/manifests/sha256:" + digest)[0], manifest)
        package = self.file("apt/arm64/pool/example.deb", b"unchanged verified package")
        for suffix in ["ubuntu", "ubuntu-ports"]:
            self.assertEqual(mirror.locate(f"/apt/arm64/{suffix}/pool/example.deb")[0], package)

    def test_bundle_preflight_rejects_empty_proxy_and_tampering(self):
        names = ["context/Dockerfile", "shared/go.mod", "shared/go.sum"]
        prefix = "assets/goproxy/example.org/module/@v/v1.0.0"
        names += [prefix + suffix for suffix in (".zip", ".mod", ".info")]
        records = []
        for name in names:
            file = self.file(name, ("fixture:" + name).encode())
            records.append({"file": name, "sha256": hashlib.sha256(file.read_bytes()).hexdigest()})
        manifest = self.root / "manifest.json"
        manifest.write_text(json.dumps(records))
        mirror.verify_inputs(self.root)
        for broken in [records[:3], [r for r in records if not r["file"].endswith(".info")],
                       records + [records[0]], records + [{"file": "../outside", "sha256": "0" * 64}]]:
            manifest.write_text(json.dumps(broken))
            with self.subTest(records=broken), self.assertRaises(ValueError):
                mirror.verify_inputs(self.root)
        manifest.write_text(json.dumps(records))
        (self.root / (prefix + ".zip")).write_bytes(b"changed")
        with self.assertRaises(ValueError):
            mirror.verify_inputs(self.root)

    def test_escape_unknown_registry_and_symlink_fail(self):
        (self.root / "outside").symlink_to("/etc")
        for url in ["/../etc/passwd", "/%2e%2e/etc/passwd", "/outside/passwd", "/v2/foreign/image/manifests/latest", "/v2/library/ubuntu/uploads/anything"]:
            with self.subTest(url=url), self.assertRaises(ValueError):
                mirror.locate(url)

    def test_real_head_and_bounded_range(self):
        content = b"0123456789abcdef"
        self.file("registry/library/ubuntu/blobs/sha256:" + hashlib.sha256(content).hexdigest(), content)
        server = mirror.ThreadingHTTPServer(("127.0.0.1", 0), mirror.Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(thread.join, 2)
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        url = f"http://127.0.0.1:{server.server_port}/v2/library/ubuntu/blobs/sha256:{hashlib.sha256(content).hexdigest()}"
        client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with client.open(urllib.request.Request(url, method="HEAD"), timeout=2) as response:
            self.assertEqual(response.headers["Content-Length"], "16")
            self.assertEqual(response.read(), b"")
        with client.open(urllib.request.Request(url, headers={"Range": "bytes=3-8"}), timeout=2) as response:
            self.assertEqual(response.status, 206)
            self.assertEqual(response.headers["Content-Range"], "bytes 3-8/16")
            self.assertEqual(response.read(), b"345678")
        with self.assertRaises(urllib.error.HTTPError) as failure:
            client.open(urllib.request.Request(url, headers={"Range": "bytes=32-48"}), timeout=2)
        self.assertEqual(failure.exception.code, 416)
        failure.exception.close()


class ReleaseEvidenceTests(unittest.TestCase):
    def test_native_scope_is_explicit_and_does_not_weaken_default(self):
        line = "ANAS_RELEASE_IMAGE_METADATA=" + json.dumps({"architecture": "amd64",
            "image_id": "sha256:" + "b" * 64, "size": 2048,
            "entrypoint": ["/usr/bin/tini", "--", "/usr/local/bin/anas-entrypoint.sh"]})
        self.assertTrue(driver.release_metadata(line, architectures=("amd64",))[1])
        self.assertFalse(driver.release_metadata(line)[1])
        self.assertFalse(driver.release_metadata(line, architectures=("arm64",))[1])
        self.assertFalse(driver.release_metadata(line + "\n" + line, architectures=("amd64",))[1])
        self.assertFalse(driver.release_metadata("", architectures=("amd64",))[1])
        for scope in [(), ("amd64", "amd64"), ("unknown",)]:
            with self.subTest(scope=scope), self.assertRaises(ValueError):
                driver.release_metadata(line, architectures=scope)

    def test_both_architectures_require_exact_metadata(self):
        def line(arch):
            return "ANAS_RELEASE_IMAGE_METADATA=" + json.dumps({"architecture": arch, "image_id": "sha256:" + "a" * 64,
                "size": 1024, "entrypoint": ["/usr/bin/tini", "--", "/usr/local/bin/anas-entrypoint.sh"]})
        valid = line("arm64") + "\n" + line("amd64")
        self.assertTrue(driver.release_metadata(valid)[1])
        for text in ["", line("arm64"), valid + "\n" + line("arm64"), valid + '\nANAS_RELEASE_IMAGE_METADATA={"size":',
                     valid.replace('"size": 1024', '"size": 0'), valid.replace('"size": 1024', '"size": true'), valid.replace('/usr/bin/tini', '/bin/sh')]:
            with self.subTest(text=text):
                self.assertFalse(driver.release_metadata(text)[1])


if __name__ == "__main__":
    unittest.main()
