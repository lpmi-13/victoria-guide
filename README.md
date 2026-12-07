# VictoriaMetrics Guide

A three-lesson, two-mode lab in VictoriaMetrics' native vmui. The current scope follows [the remote lab plan](../plan-docs/VICTORIAMETRICS_REMOTE_LAB_PLAN.md). The broader guide plan's Solo mode, extra scenarios, operator tracks, and scoring are deferred.

For completed work and the next-session queue, see [LEDGER.md](LEDGER.md).

| Lesson ID | Learner finding | vmui evidence |
| --- | --- | --- |
| `orientation` | Interpret a counter, its labels, graph, and table | Query over a useful window |
| `service` | Find the service whose error ratio changed from baseline | A rate and a per-job error ratio |
| `cardinality` | Find the metric and ID-like label behind many series | Cardinality rankings and a query check |

Each lesson runs in **Demonstration** and **Guided** mode. The same key creates the same relative fleet and onset at a fresh run time; a new key changes the affected service, onset, and cardinality metric, label, and series count. One run is active per playground.

## Local start

Requires Docker and Compose. From this directory:

```bash
docker compose up -d --build
```

Open <http://localhost:8080>. If port 8080 is in use, set `LAB_PORT=18080` for the Compose command. The first lesson click creates a fresh run network, VictoriaMetrics, vmagent, and a fleet exporter. Preparation took about 33 seconds in a warm local Docker test; measure it again on iximiuz.

```bash
go test ./...
npm ci
npm run build:web
```

`docker compose down` stops the two core services. A running lesson can be ended through **Stop** or **Return to lessons**; that removes its three run containers and network. The controller also reclaims an earlier run when a new lesson starts.

## How evidence is checked

The Go controller imports three hours of samples through VictoriaMetrics' JSON-lines API. The live exporter computes its request counters and request-duration histogram from the same seeded functions, and vmagent scrapes it every 5 seconds. Before it returns a ready run, the controller checks a live scrape, the baseline, the affected ratio change, the steady gateway decoy, and cardinality rankings.

The gateway injects the TypeScript coach into vmui and proxies only read endpoints. It observes the actual query response. A native **Execute** click plus a nonempty result is required for a query step; loading a saved URL or merely typing text does not pass. The cardinality step similarly needs a click into the explorer and a successful ranking response. The service ratio validator compares observed series before and after the seeded onset; equivalent expressions can pass. The brief and lower hints do not expose the affected service.

Demonstration moves a visible cursor, clicks vmui controls, fills the native Query field, waits for the actual result, and then advances. The coach uses vmui's mobile menu and controls drawer on narrow screens. Guided mode offers five hints per step, including **Show me**, with an unscored evidence check. Completion leaves the run open for 10 minutes or until the learner returns to the launcher.

## Packaging for iximiuz

`iximiuz/manifest.yaml` defines one Docker VM with a new-window Lab tab and a 2 vCPU / 4 GiB / 12 GiB starting allocation. `iximiuz/build-rootfs-image.sh` builds the first-party images, saves them with pinned VictoriaMetrics v1.157.0 and vmagent images, and builds a rootfs image.

Run `bash iximiuz/publish-rootfs-image.sh` to build and push the rootfs, pin the manifest to its immutable digest, and create or update the iximiuz playground. The first run publishes `v1`; each later run increments the tag. A specific new `vN` tag can be passed as an argument. The first package push may create a private GHCR package. Set its visibility to public in GitHub package settings, then run `bash iximiuz/publish-rootfs-image.sh --sync-remote` to finish syncing. The script checks anonymous pull access before syncing.

Start a session with `labctl playground start <name>`, using the `name` in `iximiuz/manifest.yaml`. The proposed machine size, cold boot and reset times, memory peak, browser behavior behind the iximiuz HTTP proxy, and session idle lifetime still require measurement on iximiuz.

## Source map

- `internal/world`: deterministic fleet, historical import, live metrics
- `cmd/vmguide/controller.go`: disposable Docker run and readiness checks
- `cmd/vmguide/gateway.go`: launcher API, read-only proxy, query evidence, lesson state
- `web/coach.ts`: native vmui adapter and coach panel
- `ops/vmagent.yml`: scrape path
- `iximiuz/`: rootfs and playground packaging
