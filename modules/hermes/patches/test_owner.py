"""Run against the patched v0.22.6 tree with its dashboard test fixtures."""
import pytest

from hermes_cli.dashboard_auth import InvalidCodeError, ProviderError
from test_self_hosted_provider import _make_provider, _mint_id_token, rsa_keypair

OWNER = "11111111-1111-4111-8111-111111111111"
OTHER = "22222222-2222-4222-8222-222222222222"


@pytest.mark.parametrize("owner", ["", "unknown", "00000000-0000-0000-0000-000000000000", OTHER])
def test_reject_foreign_session(monkeypatch, rsa_keypair, owner):
    provider = _make_provider(rsa_keypair)
    monkeypatch.setenv("ANAS_INSTANCE_OWNER", owner)
    signed = _mint_id_token(rsa_keypair, sub=OWNER)
    with pytest.raises(InvalidCodeError):
        provider._claims_for(signed)
    with pytest.raises(InvalidCodeError):
        provider._verify_id_token(signed)


def test_only_signed_owner(monkeypatch, rsa_keypair):
    provider = _make_provider(rsa_keypair)
    monkeypatch.setenv("ANAS_INSTANCE_OWNER", OWNER)
    assert provider._claims_for(_mint_id_token(rsa_keypair, sub=OWNER))["sub"] == OWNER
    with pytest.raises(ProviderError, match="Audience"):
        provider._claims_for(_mint_id_token(rsa_keypair, sub=OWNER, aud="wrong-client"))


def test_no_alternate_dashboard_provider():
    from hermes_cli.dashboard_auth import registry

    class Alternate:
        name = "self-hosted"

    for add in (registry.register_provider, registry.register_global_provider):
        with pytest.raises(ValueError, match="owner-bound"):
            add(Alternate())
