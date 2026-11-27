# Fork reliability release

This fork builds and publishes `ghcr.io/fanhuadesenlinnn/frp-panel` from its own
`main` branch. Production compose files should pin the published digest; the
`sha-<full commit>` tag identifies the source used for the image. No sources,
credentials or production databases need to be uploaded to a VPS.

## Changes

- Status RPCs time out after 8 seconds. The frontend has a 12-second HTTP limit
  and shows offline, timeout and query errors instead of indefinite loading.
- Requests are cleaned up on every exit. Duplicate or late replies cannot block
  the receive loop. gRPC writes are serialized on both ends.
- A replacement registration closes its old stream; the old receiver cannot
  delete the new connection. EOF, cancellation and registration failures return
  to the reconnect loop. Transport keepalive detects broken connections.
- Client/server configuration pulls are serialized and bounded. Child cleanup
  removes only children absent from the desired configuration. Active children
  are preserved when a pull fails. Client process lifecycle and config maps are
  synchronized, and Stop waits for the old service to finish.
- `FRPP_RUNTIME_STATUS_FILE` opts a client into an atomic, private JSON report
  every five seconds. It contains its PID, report time, RPC registration and
  FRP tunnel phases, never credentials. The Lazycat supervisor checks freshness
  and PID. A `running` tunnel does not prove the backend service is reachable.

## Build and verification

```sh
cd www
pnpm install --frozen-lockfile
pnpm lint
pnpm build
cd ..
go test -race ./services/rpc ./services/clientrpc ./services/client ./biz/client
docker buildx build -f Dockerfile.standalone \
  --platform linux/amd64,linux/arm64 \
  --build-arg GIT_COMMIT="$(git rev-parse HEAD)" \
  --build-arg VERSION=reliability --tag YOUR_IMAGE --push .
```

The fork workflow also compiles both Linux architectures and publishes the
image. Inherited upstream publishing workflows are restricted to the upstream
repository so this fork never attempts to publish into `vaalacat`'s registry.

## Rollout and rollback

Back up the SQLite database with SQLite's online backup API, compose/environment
files, and the running image ID before updating. Back up Lazycat client config
and its image reference separately. Update the Master first, then Servers, then
clients. The Master includes its default Server, so restarting it reconnects
existing tunnels. Keep old images until verification is complete.

Verify status queries, a real HTTP/Range request through a tunnel, and recovery
following a controlled Server restart. To roll back, restore the previous image
references and recreate the services. No schema migration is introduced; leave
the database in place unless a separately confirmed data rollback is required.
