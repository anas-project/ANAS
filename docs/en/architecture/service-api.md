# anasd service authorization and backend credential API

Status: Current model. The code is implemented; scope and verification results are tracked in the [implementation plan](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/service-api.md).

Requirements: `SVCAPI-R-001` through `SVCAPI-R-018`, in the [requirements matrix](https://github.com/anas-project/ANAS/blob/master/dev-docs/requirements/service-api.md).

## Responsibilities and request flow

Each portal deployment uses one service identity and one token. The portal server checks the current account state, administrator permission, application visibility and existing five-minute recent-authentication window. When that window expires, the portal verifies the administrator's own password; this password is never sent to anasd.

anasd trusts the calling server's user authorization decision while limiting its API, workspace and object access on every request. A service token never becomes a console `owner` identity and does not replace console sessions, CSRF or existing one-use step-up proofs. Other servers can register separate clients and reuse this mechanism; every additional data API still requires an explicit implementation and permission registration in anasd.

```mermaid
sequenceDiagram
    participant U as Administrator
    participant P as Portal server
    participant A as anasd
    participant S as Current deployment credential source
    U->>P: Get backend login information
    P->>P: Check current permissions, visibility and recent authentication
    P->>P: Read service token from the read-only mount
    P->>A: HTTPS request with Bearer token and application ID
    A->>A: Reload host grants and match service, API, workspace and object
    A->>S: Read current username and password
    A->>A: Persist access audit
    A-->>P: Return login information, Cache-Control: no-store
    P-->>U: Show separate username and password copy buttons
```

The submitted `actor` is a user identifier declared by the calling service and used only for audit correlation. It is never an authorization input and cannot expand the service grant.

## Host configuration and permissions

During bootstrap on a root LAN console with host actions enabled, Gopeed registration occurs only after a confirmed workspace save. The root-owned 0600 file `console_store/gopeed-bootstrap.json` binds one workspace, its path, non-root UID/GID and domain. Deselecting Gopeed and confirming again during bootstrap removes the automatic grant. Manual grants are retained.

Without Gopeed, the same file records only the workspace and domain so the console can load the Lego certificate. It grants no service access and does not require a non-root workspace owner.

Setup reuses an existing Lego origin and a uniquely matching dedicated identity. Otherwise it uses `https://anas.<application-base-domain>:<console-port>` (omitting port 443) with certificates under the workspace’s `data/lego/certs/certificates`. The default credential root is `console_store/gopeed-clients` unless configured. The generated client ID is `gopeed`. Its only grant is `runtime.instances.control` for resource `gopeed` in this workspace. Disabled, conflicting, mismatched or broader grants cannot be reused. Before changing or revoking the binding, stop the service, check the registration and host configuration, remove obsolete registration and restart. Keep tokens outside workspace configuration. Registration readiness does not imply DNS or certificate readiness.

Other service grants belong in root-managed `anasd.yml`, outside workspace configuration. Add this fragment to the existing [service configuration](/en/reference/anasd-service-configuration); `main` must already be registered in `workspaces`.

```yaml
service_api:
  credentials_dir: /var/lib/anas/service-clients
  clients:
    - id: user-portal
      enabled: true
      uid: 65532
      gid: 65532
      grants:
        - permission: application.credentials.read
          workspace: main
          resources:
            - traefik-admin
            - ddns-go-admin
            - collabora-admin
        - permission: userdata.limits.read
          workspace: main
          resources: [userdata]
        - permission: userdata.limits.write
          workspace: main
          resources: [userdata]
```

| Field | Meaning |
| --- | --- |
| `credentials_dir` | Dedicated absolute directory managed by anasd. It must not overlap a registered workspace or backup target, including resolved symlink paths. The delivery layer rejects symlink ancestors. |
| `clients[].id` | Independent service identity; 1–64 letters, digits, underscores or hyphens, with no duplicates. |
| `enabled` | Explicit enablement. Missing or `false` means no issuance, renewal or authentication. |
| `uid` / `gid` | Host ownership of the delivered token file. The portal process defaults to `65532:65532`. |
| `grants` | A single grant must match the permission, workspace and one resource; scopes cannot be combined across separate grants. |
| `permission` | Supports `application.credentials.read` and exact `runtime.instances.control` for frozen-instance inspect/start/stop, not arbitrary Docker or host commands. Mail additionally supports `mail.ingress.install` and independent `mail.outbound.configure`, both scoped only to `mail`. The portal reads and changes Home and shared-directory usage limits with `userdata.limits.read` and `userdata.limits.write`, scoped only to `userdata`. |
| `workspace` / `resources` | Exact workspace ID and explicit application IDs; wildcard scopes are rejected. |

Every service authentication and maintenance cycle reloads and validates host configuration through `LoadService`. Disabling or deleting a client, or removing a grant, takes effect on the next request. Invalid or unreadable configuration fails authentication instead of retaining stale grants. Workspace registration and the delivery directory are fixed at process start; changes require a restart. Adding the entire `service_api` block for the first time also requires a restart to install the API surface.

The mail installation and outbound configuration APIs recheck the service identity and workspace grant before returning success. If either changes during the call, they return an unknown outcome. The underlying operation may already have completed; this check does not make it atomic with revocation, so inspect its actual state first.

The configuration file containing service grants must be outside registered workspaces. A workspace restore may change the active application and password but cannot restore revoked host authorization. The service-token directory is not a backend-password replica and is outside workspace backup and restore.

The mail installation candidate keeps per-workspace operation journals in a private sibling `mail-installations` directory. When the grant is configured, that directory must not overlap the service token directory, console store, any workspace or backup destination, including after resolving symlinks. Cloud operations and configuration commits are serialized per workspace; the service grant is rechecked for provider requests and before committing configuration. Audit records only the service identity, its declared person anchor and operation ID. `actor` remains a declaration: the calling mail service must revalidate its administrator before preparation and commit. The candidate mail UI is connected, while journal backup and recovery, real cloud operation and delivery acceptance remain outstanding; the grant does not mean mail is enabled.

A `vps-ssh` forwarding installation must provide the separate delivery domain, Cloudflare account and zone IDs, and distinct zone routing and account destination tokens together; direct receipt omits them. The host binds the delivery domain to both VPS runtime configuration and source identity, and hands the Cloudflare tokens to the local Secret transaction without sending them to the VPS. Account destination permission covers the whole Cloudflare account; this connection does not establish destination verification or delivery.

## Token delivery and lifecycle

The default token lifetime is 15 minutes, with maintenance every 30 seconds. These are internal defaults, without YAML tuning fields. Normal renewal preserves the token value. anasd retains only token digests, expiry and delivery identity in memory; plaintext is delivered through the dedicated file.

| Situation | Behavior |
| --- | --- |
| Portal stopped, anasd running | Enabled clients remain renewed; the portal reads a valid token when it returns. |
| anasd restart, including a long host shutdown | Startup issues and atomically replaces the token. An existing delivery file cannot establish its own validity. |
| Expired token, missing file or changed UID/GID | A still-enabled client receives a newly issued token. |
| Client disabled/deleted, or entire configuration block removed | Authentication fails immediately and maintenance withdraws the delivery token. Restart does not restore revoked authorization. |
| Maintenance failure | No longer valid tokens are rejected; errors omit token values and maintenance retries on the next cycle. |

The path is `<credentials_dir>/<client-id>/token`. The root directory is daemon-owned with mode `0700`; each client directory is owned by the daemon UID and client GID with mode `0710`; the token has the configured UID/GID and mode `0400`. With the default root system service, these are a root-owned parent, `root:65532` client directory and `65532:65532` token file. anasd must have permission to set those owners and modes; arbitrary non-root services cannot be assumed to provision files for the portal UID.

Mount the client directory read-only, never the entire delivery root or the token file alone. Atomic token replacement requires a directory mount for the portal to see the new file. The portal rereads the token for each retrieval; on 401, it retries once only if the file now contains a different token. Clients do not need an expired credential to obtain a new one, and there is no public refresh endpoint.

## Backend credential API

```text
POST /api/v1/service/workspaces/{ws}/applications/{application}/credentials
Authorization: Bearer <service-token>
Content-Type: application/json

{"actor":"current-user-stable-anchor","request_id":"optional-correlation-id"}
```

The endpoint is available only through the direct TLS listener in `full` state. Plaintext, bootstrap/enrollment state and the trusted-proxy listener return 404. Existing Host validation remains in effect. The request accepts no query parameters, arbitrary secret keys or host paths; JSON rejects unknown fields and duplicate keys. `actor` is required and limited to 256 bytes; optional `request_id` is limited to 128 bytes. Both reject control characters and surrounding whitespace.

Success includes `api_version`, `workspace_id`, `application`, `username`, `password` and `url`, with `Cache-Control: no-store` and `Pragma: no-cache`. An invalid token returns 401; an unmatched service scope returns 403. Unregistered, hidden, disabled, IAM-connected, non-local or undeclared credential entries never return a password. Audit failure returns 503 without credentials.

The anasd audit type is `service.application.credentials.read`, with `Actor` set to `service:<client-id>`. It records workspace, application, client, `actor_source: service_declared`, the declared user and optional request correlation ID. The audit event structure cannot accept a token, password, username or complete response. The portal retains its own operation audit; closing or leaving the credential dialog clears its page state. Clipboard contents already copied remain under the user's control.

## Credential sources and initial applications

The API reads only an active, running deployment using the shared workspace read lock. It does not execute Hooks or log in to the target backend. The public application catalog exposes only credential availability; source references are frozen in the deployment's Module declarations.

| Application ID | Source |
| --- | --- |
| `traefik-admin` | Declared local administrator record and the existing Secret Store. |
| `ddns-go-admin` | Declared local administrator record and the existing Secret Store. |
| `collabora-admin` | Explicit administrator settings in the active deployment's Module `.env`. |

No additional backend-password replica is created. Rotation reads the current Secret Store; deployment changes read the new deployment. Unapplied desired configuration is never treated as the active password. Older deployments without credential source declarations remain unavailable until the relevant Module is applied again. LAM directory passwords, IAM recovery accounts, ForwardAuth entries and external applications are not enrolled merely because they lack OIDC.

## Portal integration and recovery

1. Ensure anasd has valid TLS, is in `full` state, and its direct HTTPS origin is reachable and resolvable from the portal. The hostname must be allowed by `allowed_dns_hosts` and covered by the certificate. The portal reuses its existing CA-verifying transport and never skips certificate verification.
2. Register the client and grant in host `anasd.yml`, then start or restart anasd. On first installation, let anasd create the delivery directory and token before deploying the portal, preventing Docker from creating a host mount with incompatible permissions. The example `/var/lib/anas/service-clients` fits the default systemd service's writable paths; other locations require matching host write permissions.
3. Set all three workspace `user_portal` parameters and apply through the normal deployment process:

   ```yaml
   service_api_url: https://anas.example.test:8080
   service_api_workspace: main
   service_api_credentials_dir: /var/lib/anas/service-clients/user-portal
   ```

   `service_api_url` is an origin without `/api/v1`. The directory must belong only to this client. Compose mounts it read-only at `/run/anas/service-client`, and the portal reads `/run/anas/service-client/token`.

4. An authorized administrator can open a declared backend, reuse the five-minute recent authentication and retrieve or copy the login information. The service token never reaches the browser.

If the delivery directory is already mounted but the token is temporarily missing, anasd is not ready, or credential reading fails, only retrieval becomes unavailable. Once anasd updates the file, subsequent requests recover without redeploying the portal. Diagnose host client enablement, exact grants, file permissions, the direct URL and certificate, and sanitized audit records. Restoring a workspace cannot restore service authorization.

`mail.outbound.configure` is a separate service grant for the default sending profile. The host preserves other profiles and domain overrides and saves the result through the configuration and Secret transaction; the caller must authenticate the current administrator. `configured` means the configuration was saved, not that DMS was deployed, queued messages handled, or mail delivered. Do not blindly retry an unknown result. The candidate administrator page is connected; it checks user authorization before and after the call, but revocation during the host commit has not yet been accepted.

`mail.ingress.install` also supports a `cloud-relay` source handoff. It attaches an already running VPS over certificate-verified HTTPS, checking source identity, capacity, domains and the notification challenge using the same workspace authorization, operation journal and configuration transaction. Reader, control and optional notification tokens must be distinct and are not returned. The call does not install a VPS or enable public mail routing. Before returning installation success, the host rechecks the same service identity and workspace grant. Revocation or identity change during the call produces an unknown result because cloud resources or configuration may already have changed; do not blindly retry. This recheck does not make revocation atomic with cross-system operations.


### Dedicated local mail-install socket

The host may explicitly configure `mail_install_socket: {directory: /run/anas/mail-install, group_id: 65532}` and grant an enabled service identity in that group `mail.ingress.install` or `mail.outbound.configure` for its workspace. Each capability requires its own grant. The directory must be provisioned for the anasd runtime owner and configured group with mode `0750`; every ancestor must be owned by root or the daemon owner and not writable by group or others, and symlinks are rejected. At startup the directory may contain only the service lock and socket, never the service configuration or TLS private keys. anasd holds an exclusive lock and creates `install.sock` with mode `0660`; only an owned, demonstrably inactive stale socket may be removed. Configuration and directory changes require an anasd restart.

This listener exposes only the mail ingress installation and default outbound configuration routes, each requiring its own grant, and retains TLS, state, service token, workspace grant, reauthorization and audit checks. Since a Unix connection has no TCP local address, its Host must be a loopback IP or an explicitly allowed host DNS name, and any port must match the console port; it does not expose general administration or credential reads. The mail module mounts `service_api_socket_dir`; `service_api_url` still must match the host TLS certificate and allowed Host. Real container mounts, installation and recovery remain unaccepted.
