# Deployment

Production runs at `https://hunt.pifia.net` on the VPS reachable as
`ssh tao`. Deployment is just copying a binary; host setup is already in
place.

## Host setup (already configured)

- systemd unit `hunt.service`: `Type=simple`, `User=dev`,
  `WorkingDirectory=/home/dev/hunt`, `Environment=ADDR=127.0.0.1:18085`,
  `ExecStart=/home/dev/hunt/hunt`, `Restart=always`, `RestartSec=3`.
- nginx vhost `hunt.pifia.net`: TLS via Let's Encrypt/certbot, reverse
  proxy to `127.0.0.1:18085`, HTTP redirect to HTTPS, and an `/events`
  location with `proxy_buffering off` so SSE snapshots are not buffered.
- Logs: `ssh tao journalctl -u hunt`.

## Deploying

`deploy.sh` cross-compiles for linux/amd64
(`CGO_ENABLED=0 GOOS=linux GOARCH=amd64`, so it works from the
android/arm64 dev device), copies the binary to the host, replaces it by
rename (never writing a running executable in place), restarts the
service, and polls the public URL until it answers.

```
./deploy.sh
```

The script is POSIX `sh` — `sh deploy.sh` and `bash deploy.sh` both
work. On the dev device the repository sits on a filesystem without the
executable bit, so use `sh deploy.sh` there.

Overridable: `DEPLOY_HOST` (default `tao`), `DEPLOY_DIR` (default
`/home/dev/hunt`), `HEALTH_URL` (default the public root).

## Listen address

The server binds to `ADDR` (full `host:port`) when set, which is what
the systemd unit provides; otherwise it falls back to `:8080` for local
development.

## Notes

- A deploy restart discards all in-memory players, positions, and noise
  fields. Player cookie signatures are keyed with a per-process secret,
  so after a restart existing clients receive a new identity.
- TLS and the proxy config are host concerns, not application concerns
  — the binary only ever speaks plain HTTP to localhost.
