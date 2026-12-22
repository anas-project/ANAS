"""Launch the pinned dashboard only on the instance-private bridge."""

import http.client
import ipaddress
import json
import os
import re
import socket
import sys
from urllib.parse import urlsplit


def dashboard_args(env, resolve=socket.getaddrinfo):
    alias = env["ANAS_INSTANCE_BIND_NAME"]
    port = env["ANAS_INSTANCE_PORT"]
    if not re.fullmatch(r"u-[a-f0-9]{32}-private", alias):
        raise ValueError("invalid instance alias")
    if not re.fullmatch(r"[1-9][0-9]{0,4}", port) or int(port) > 65535:
        raise ValueError("invalid dashboard port")
    for key in ("ANAS_INSTANCE_PUBLIC_URL", "ANAS_INSTANCE_OIDC_ISSUER"):
        url = urlsplit(env[key])
        if url.scheme != "https" or not url.hostname or url.username is not None or url.fragment or url.query:
            raise ValueError("invalid dashboard authority")
    if env.get("ANAS_INSTANCE_OIDC_CLIENT_ID") != "anas-hermes" or env.get("ANAS_INSTANCE_OIDC_CLIENT_SECRET"):
        raise ValueError("expected the public Hermes client")
    addresses = {
        ipaddress.IPv4Address(row[4][0])
        for row in resolve(alias, int(port), socket.AF_INET, socket.SOCK_STREAM)
    }
    if len(addresses) != 1:
        raise ValueError("ambiguous private network")
    addr = addresses.pop()
    if not any(addr in ipaddress.ip_network(net) for net in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")):
        raise ValueError("invalid private network")
    return [sys.executable, "-m", "hermes_cli.main", "dashboard",
            "--no-open", "--skip-build", "--host", str(addr), "--port", port]


def ready(host, port, authority):
    # Talk only to the private listener. Do not follow redirects or proxies.
    conn = http.client.HTTPConnection(host, int(port), timeout=2)
    try:
        conn.request("GET", "/api/health", headers={"Host": authority})
        response = conn.getresponse()
        if response.status != 200:
            return False
        body = response.read(4097)
        if len(body) > 4096:
            return False
        status = json.loads(body)
        return (isinstance(status, dict) and status.get("ok") is True
                and status.get("auth_required") is True)
    finally:
        conn.close()


if __name__ == "__main__":
    args = dashboard_args(os.environ)
    if sys.argv[1:] == ["--health"]:
        authority = urlsplit(os.environ["ANAS_INSTANCE_PUBLIC_URL"]).netloc
        sys.exit(0 if ready(args[-3], args[-1], authority) else 1)
    if sys.argv[1:]:
        sys.exit("unexpected dashboard command")
    os.environ["HERMES_HOME"] = "/opt/data"
    os.environ["HOME"] = "/opt/data"
    for key in ("PUBLIC_URL", "OIDC_ISSUER", "OIDC_CLIENT_ID", "OIDC_SCOPES"):
        os.environ["HERMES_DASHBOARD_" + key] = os.environ["ANAS_INSTANCE_" + key]
    os.environ.pop("HERMES_DASHBOARD_OIDC_CLIENT_SECRET", None)
    os.execv(sys.executable, args)
