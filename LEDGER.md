# VictoriaMetrics Guide ledger

Last updated 2026-12-07. This is the handoff record for this repository. The current first-release scope is [VictoriaMetrics Remote Lab](../plan-docs/VICTORIAMETRICS_REMOTE_LAB_PLAN.md); the [broader Guide plan](../plan-docs/VICTORIAMETRICS_GUIDE_PLAN.md) supplies later ideas. Read [README.md](README.md) for local setup and a source map.

## Current state

- Commit `10a015b` (`initial commit`) contains the three-lesson, two-mode local implementation. The working tree was clean before this ledger update.
- The local Docker lab and browser checks passed. The final rootfs image was built locally as `ghcr.io/lpmi-13/victoria-guide-rootfs:v1` (local image ID `ae21f02e4d0a`). It has **not** been pushed or tested in an iximiuz playground.
- `iximiuz/manifest.yaml` still names the mutable `v1` staging tag. Replace it with the published immutable digest before a release or playground audit. The proposed 2 vCPU / 4 GiB / 12 GiB allocation has not been measured on iximiuz.
- Solo mode, the eight-scenario catalog, operator tracks, scoring, and application repair belong to later work, per the Remote Lab plan.

## Implemented and checked locally

| Area | State and evidence |
| --- | --- |
| Run stack | One disposable Docker network per run with VictoriaMetrics v1.157.0, vmagent, and a shop exporter. The controller imports three hours of history, starts live scrapes, checks `up`, the reference error-ratio change, the steady gateway decoy, and cardinality evidence, then opens vmui. Stop and Return remove the run containers and network. |
| Seeded data | A key determines the affected service, onset, cardinality family and ID label, and series count. Historical and live request counters and a request-duration histogram come from the same functions. |
| Learner flow | Launcher, short brief, Demonstration, Guided hints and answer checks, recap, ten-minute Keep exploring choice, and a movable coach inside native vmui. The gateway observes successful query/cardinality responses and requires a native UI action; loading a URL alone does not satisfy a step. |
| Local browser audit | Playwright CLI completed all three lessons in both modes on desktop. Guided service rejected a busy-gateway answer and accepted the affected service and time. Different keys produced different cardinality metric/label answers. Narrow-screen checks completed orientation and cardinality Demonstrations and the orientation Guided query step, including vmui's mobile menu and time-range drawer. Reload, pause/resume, and exploration controls were exercised locally. These checks were manual; no committed browser regression suite exists yet. |
| Build checks | `rtk go test ./...` passed 6 tests in 2 packages; `rtk npm run build:web` passed; shell syntax and Compose/manifest YAML parsing passed; `rtk bash iximiuz/build-rootfs-image.sh` built the final local rootfs image. |

The local launcher was last run at `http://localhost:18080` because port 8080 was occupied. The browser run was stopped after testing; the gateway and controller remained up. Treat local processes and images as disposable and recheck them in a new session.

## Next work, in order

1. **Publish and pin the rootfs.** Run `iximiuz/publish-rootfs-image.sh` with the intended GHCR account, record its digest, replace the manifest drive source with `oci://<repo>@sha256:<digest>`, and verify an anonymous digest pull. Then sync or create the iximiuz playground and read back its manifest. This is an external publication step; the local `v1` image is only a build artifact.
2. **Audit a fresh iximiuz run.** Confirm the init task finishes and the Lab tab opens in a new window. In a browser behind the iximiuz HTTP proxy, exercise all three lessons in Demonstration and Guided at desktop and narrow widths. Check coach injection, real vmui actions and results, cardinality navigation, wrong-answer rejection, reload, pause/resume, Keep exploring, expiry, and reset. Prefer the Playwright CLI for headless browser interaction, per the user's request.
3. **Measure platform gates.** Record cold boot to launcher, mode click to queryable vmui, reset time, peak memory during import and cardinality, disk use, and session idle lifetime during a lesson and Keep exploring. Local warm preparation was roughly 33–40 seconds; do not use that as an iximiuz figure. Adjust the proposed machine size or run lifecycle if the measured behavior warrants it.
4. **Close remaining acceptance gaps.** Add a repeatable browser audit that fails if Demonstration advances without native vmui actions or successful results. Exercise more equivalent MetricsQL forms against the result-based service validator; it currently combines result checks with lightweight expression-text guards, not the VictoriaMetrics MetricsQL parser described in the broader plan. Have a new-to-vmui learner finish Guided service and cardinality using the brief and hints, and record where the wording or controls need work. Rebuild and republish exact tested bytes after any changes.

Do not mark the first release complete from the local checks alone. Its release gates require the fresh playground and learner audit above.
