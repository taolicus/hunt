# Deploy production instance

Publish the app at a new `hunt.pifia.net` subdomain on the `tao` VPS,
following the deployment pattern of the sibling `../asteroids` project:
one binary under `/home/dev`, a systemd unit, an nginx TLS vhost, and a
repository deploy script.

## Scope

- Create the host directory, systemd unit, and nginx vhost.
- Provision a Let's Encrypt certificate for `hunt.pifia.net`.
- Add `deploy.sh` and record the host setup in `features/deployment.md`.

## Acceptance criteria

- `hunt.service` runs the binary on a loopback port and restarts on failure.
- `https://hunt.pifia.net/` serves the embedded client over TLS; HTTP
  redirects to HTTPS.
- `GET /events` streams SSE through the proxy without buffering, and
  `POST /intent` accepts joystick intents.
- `sh deploy.sh` builds for linux/amd64, replaces the remote binary, restarts
  the service, and waits for the public URL.

## Outcome

Deployed and verified.

- `hunt.service` runs as `dev` from `/home/dev/hunt` on
  `ADDR=127.0.0.1:18085`.
- nginx vhost `hunt.pifia.net` proxies to that port, with an `/events`
  location that disables proxy buffering. Certbot issued the certificate
  and configured the HTTPS redirect.
- `sh deploy.sh` completed: build, copy, restart, and health check.
- Public checks: root and HTTP redirect returned the expected status codes,
  `/events` delivered the initial `state` event including `you`, and
  `POST /intent` returned 204.
