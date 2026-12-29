# master

- Fixed the Incus client build when producing ARM64 Actions Controller images on amd64 hosts.

- App-initiated logout (revision 3): `/user/logout` ends the local Forgejo session first, then sends the browser to the IAM discovery `end_session_endpoint` via OIDC RP-Initiated Logout (with the `id_token_hint` saved at sign-in, `client_id`, the registered `post_logout_redirect_uri` and a one-time `state`); the IAM ends its central session and notifies the other apps in that SSO session. The return to `/user/oauth2/anas/logout-callback` is accepted only with the `state` matching this browser's cookie. When the IAM is unavailable or publishes no `end_session_endpoint`, logout stays local.
- The back-channel receiver and RP logout now share one source patch, `0001-oidc-logout.patch`; the hook registers `POST_LOGOUT_REDIRECT_URIS` with the IAM. Real LLNG bidirectional logout E2E is pending.
- On the default port 443, the Forgejo URL and the sign-in callback, post-logout and back-channel URIs registered with the IAM no longer carry `:443`. Forgejo drops the scheme's default port from `ROOT_URL`, while LLNG matches registered URIs as exact strings, so a 443 deployment previously rejected sign-in and the logout return. Non-default ports are unchanged.
