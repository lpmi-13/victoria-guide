# VictoriaMetrics Guide ledger

Last updated 2026-12-07. This is the handoff record for this repository. The current first-release scope is [VictoriaMetrics Remote Lab](../plan-docs/VICTORIAMETRICS_REMOTE_LAB_PLAN.md); the [broader Guide plan](../plan-docs/VICTORIAMETRICS_GUIDE_PLAN.md) supplies later ideas. Read [README.md](README.md) for local setup and a source map.

## Current state

- Commit `10a015b` (`initial commit`) contains the three-lesson, two-mode local implementation. The local Docker lab and browser checks passed.
- The rootfs was published to `ghcr.io/lpmi-13/victoria-guide-rootfs:v1` with digest `sha256:ee49608ca4ff2857e150773d948776da4255c6f1f915f9d33998fb053fd15a54`. `iximiuz/manifest.yaml` pins that digest. `iximiuz/publish-rootfs-image.sh` now builds, advances the `vN` tag after the first publish, pushes, pins the digest, checks anonymous access, and syncs the playground in one command.
- The GHCR package is public; an anonymous inspect of the pinned digest succeeded. Playground `victoria-guide-febfe004` was synced and its remote manifest read back. Session `6b16d8e2f12a24153f5d66bc` is running at [iximiuz Labs](https://labs.iximiuz.com/playgrounds/victoria-guide-febfe004/6b16d8e2f12a24153f5d66bc). Its `start_lab` init task completed in 36.0 seconds. A separate public proxy URL for this session is `https://6b16d8e2f12a24153f5d66bc-097238.node-eu-14f6.iximiuz.com/`.
- A remote Playwright check through the iximiuz HTTP proxy completed the orientation Demonstration in native vmui: an early Advance did not move the step, Play used the Query controls, the result contained shop series, and the gateway recorded query and answer evidence before showing the recap. Return to lessons cleaned up the run containers; the launcher now has no active lesson. The other two lessons and Guided mode have not yet been audited remotely.
- Initial platform observations: the session was created at 16:03:47 UTC and its init task finished about 60 seconds later; the init task itself took 36 seconds. At one post-import sample, the VM used 440 MiB of 3994 MiB RAM, and its root disk used 2.9 GiB of 12 GiB. These are not peak measurements. The proposed allocation remains to be validated across the other lessons.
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

1. **Finish the remote browser audit.** In a fresh iximiuz browser run, exercise service and cardinality in Demonstration and Guided at desktop and narrow widths, plus orientation Guided. Check cardinality navigation, wrong-answer rejection, reload, pause/resume, Keep exploring, expiry, and reset. Confirm the Lab tab's new-window behavior in the iximiuz page as well as the public proxy. Prefer Playwright CLI for headless interaction.
2. **Measure platform gates.** Record mode click to queryable vmui, reset time, peak memory during import and cardinality, disk use after multiple runs, and session idle lifetime during a lesson and Keep exploring. Adjust the 2 vCPU / 4 GiB / 12 GiB allocation if measured behavior warrants it.
3. **Close remaining acceptance gaps.** Add a repeatable browser audit that fails if Demonstration advances without native vmui actions or successful results. Exercise more equivalent MetricsQL forms against the result-based service validator; it currently combines result checks with lightweight expression-text guards, not the VictoriaMetrics MetricsQL parser described in the broader plan. Have a new-to-vmui learner finish Guided service and cardinality using the brief and hints, and record where the wording or controls need work. Rebuild and republish exact tested bytes after any changes. The next normal publisher run will build and push `v2`.

Do not mark the first release complete from the orientation remote check alone. Its release gates require the remaining remote and learner audit above.
