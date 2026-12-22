from dashboard import dashboard_args
import pytest

ENV = {
    "ANAS_INSTANCE_BIND_NAME": "u-" + "1" * 32 + "-private",
    "ANAS_INSTANCE_PORT": "9119",
    "ANAS_INSTANCE_PUBLIC_URL": "https://agent.example.test",
    "ANAS_INSTANCE_OIDC_ISSUER": "https://iam.example.test",
    "ANAS_INSTANCE_OIDC_CLIENT_ID": "anas-hermes",
}


def resolve(*addresses):
    def lookup(name, port, *_):
        assert name == ENV["ANAS_INSTANCE_BIND_NAME"]
        return [(None, None, None, None, (addr, port)) for addr in addresses]
    return lookup


def test_dashboard_bind():
    args = dashboard_args(ENV, resolve("172.21.0.3"))
    assert args[-4:] == ["--host", "172.21.0.3", "--port", "9119"]
    for addresses in ([], ["172.21.0.3", "172.22.0.3"], ["0.0.0.0"], ["127.0.0.1"], ["169.254.1.1"]):
        with pytest.raises(ValueError):
            dashboard_args(ENV, resolve(*addresses))
    for key, value in (("ANAS_INSTANCE_BIND_NAME", "other"), ("ANAS_INSTANCE_PORT", "65536"),
                       ("ANAS_INSTANCE_OIDC_CLIENT_SECRET", "unexpected"),
                       ("ANAS_INSTANCE_PUBLIC_URL", "http://agent.example.test")):
        with pytest.raises(ValueError):
            dashboard_args({**ENV, key: value}, resolve("172.21.0.3"))


def test_health_requires_authentication(monkeypatch):
    import dashboard

    class Connection:
        status = 200
        closed = False

        def __init__(self, host, port, timeout):
            assert (host, port, timeout) == ("172.21.0.3", 9119, 2)

        def request(self, method, path, headers):
            assert (method, path) == ("GET", "/api/health")
            assert headers == {"Host": "agent.example.test"}

        def getresponse(self):
            return self

        def read(self, n):
            return self.body[:n]

        def close(self):
            Connection.closed = True

    monkeypatch.setattr(dashboard.http.client, "HTTPConnection", Connection)
    for code, value, expected in [
        (200, b'{"ok":true,"auth_required":true}', True),
        (302, b'{}', False),
        (200, b'{"ok":true,"auth_required":false}', False),
        (200, b'{"ok":true}', False),
        (200, b' ' * 5000, False),
    ]:
        Connection.status, Connection.body, Connection.closed = code, value, False
        assert dashboard.ready("172.21.0.3", "9119", "agent.example.test") is expected
        assert Connection.closed


def test_private_http_hop_keeps_secure_pkce():
    from starlette.requests import Request
    from starlette.responses import Response
    from hermes_cli.dashboard_auth.cookies import (
        detect_https, read_pkce_cookie, set_pkce_cookie,
    )

    request = Request({"type": "http", "scheme": "http", "path": "/", "headers": []})
    response = Response()
    set_pkce_cookie(response, payload={"state": "fixture"}, use_https=detect_https(request))
    value = response.headers["set-cookie"]
    assert value.startswith("__Host-hermes_session_pkce=")
    assert "Secure" in value and "HttpOnly" in value and "Path=/" in value
    cookie = value.split(";")[0].encode()
    callback = Request({**request.scope, "headers": [(b"cookie", cookie)]})
    assert read_pkce_cookie(callback)
