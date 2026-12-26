# Changelog

## [0.8.0-nightly.2](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.1...v0.8.0-nightly.2) (2026-12-26)


### Features

* **backend:** add /mcp, api-key rpc auth, pagination, forgejo/maven plugins and --install-service ([dc43e16](https://github.com/Aelion-Solutions/aelion-cloud/commit/dc43e16dd97505029c66b4807e16a79cc9d53ad2))
* **backend:** add /mcp, api-key rpc auth, pagination, forgejo/maven plugins and --install-service ([de49747](https://github.com/Aelion-Solutions/aelion-cloud/commit/de497476ace4d72cbf024633d6ac0a024862bebd))
* **backend:** add alerting webhooks, historical metrics, prometheus, and cron engine ([b4bbe88](https://github.com/Aelion-Solutions/aelion-cloud/commit/b4bbe886c8851ed3f5d380ff8d80ce5f499f8c65))
* **backend:** add alerting webhooks, historical metrics, prometheus, and cron engine ([ce6d1e8](https://github.com/Aelion-Solutions/aelion-cloud/commit/ce6d1e8344f10a12e3712ccc2d8b61d5c21a4417))
* **backend:** add r1-r4 orchestration, gradual rollout, node drain, and plugin scoping ([36d06b4](https://github.com/Aelion-Solutions/aelion-cloud/commit/36d06b4be2e25c5a9ad7c37d2baed9a2631722d5))
* **backend:** add r1-r4 orchestration, gradual rollout, node drain, and plugin scoping ([beaddb8](https://github.com/Aelion-Solutions/aelion-cloud/commit/beaddb866a58e6402437318d431707b04f6ad513))
* **docs:** add light/dark theme parity, theme toggle and client-side search ([0a2e90d](https://github.com/Aelion-Solutions/aelion-cloud/commit/0a2e90d7d3905c4798ffe5745c8b87ac6fcc3539))
* **docs:** add light/dark theme parity, theme toggle and client-side search ([4dc24c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/4dc24c731a8e97e31b52265e77b5142f07e7bd33))
* **fleet:** add remote updater, plugin lifecycle, and graceful drain ([3f67401](https://github.com/Aelion-Solutions/aelion-cloud/commit/3f67401e6aafa9f504af2163915e778c68b1bf3d))
* **fleet:** add remote updater, plugin lifecycle, and graceful drain ([354a8c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/354a8c7673148891bb24c780f0a328c44da27008))
* **frontend:** add cmd-k palette, url tabs, live onboarding, scaling builder and plugin providers ([9109bf4](https://github.com/Aelion-Solutions/aelion-cloud/commit/9109bf4aa3f285ad8d125b1d522372eccd107861))
* **frontend:** add cmd-k palette, url tabs, live onboarding, scaling builder and plugin providers ([b987588](https://github.com/Aelion-Solutions/aelion-cloud/commit/b987588c3cfe8568452b2fa48d87fbabb96a7690))
* **frontend:** add notifications, schedules, updates, metrics, plugins, and drain ui ([86515a5](https://github.com/Aelion-Solutions/aelion-cloud/commit/86515a58c55a17a2c89a760b45ade530729179a9))
* **frontend:** add notifications, schedules, updates, metrics, plugins, and drain ui ([f36eb6a](https://github.com/Aelion-Solutions/aelion-cloud/commit/f36eb6a1c4762552273e3aac5ac70e965b89f2cb))
* **frontend:** unify monaco file editor, upgrade file browser and ansi console ([789c6d7](https://github.com/Aelion-Solutions/aelion-cloud/commit/789c6d76cb81211a65020f40899684a1659b0fbb))
* **frontend:** unify monaco file editor, upgrade file browser and ansi console ([208874d](https://github.com/Aelion-Solutions/aelion-cloud/commit/208874d75539151004c71a4805e8d5231b8d79fb))
* **ops:** add pure-stdlib systemd sd_notify watchdog for panel and daemon ([1f25961](https://github.com/Aelion-Solutions/aelion-cloud/commit/1f259618dc20cd3f7959979bbc72257e7f8a3e09))
* **ops:** add pure-stdlib systemd sd_notify watchdog for panel and daemon ([ee1442a](https://github.com/Aelion-Solutions/aelion-cloud/commit/ee1442a5ac47a6b74a77b48789406f9fbb9aab63))
* **plugins:** add stale JAR cleanup, semver sort, and private sources ([9f33477](https://github.com/Aelion-Solutions/aelion-cloud/commit/9f334774a7f311e54f658a0f5a9e05cc1e3e20a9))
* **plugins:** stale JAR cleanup, semver sorting, per-package overrides, and private GitHub plugin sources ([5c83230](https://github.com/Aelion-Solutions/aelion-cloud/commit/5c8323078d290d1f9c9b724bb1beaa307d5d3543))
* **servers:** add REST console command endpoint for API keys ([faf621a](https://github.com/Aelion-Solutions/aelion-cloud/commit/faf621af05ca43ab5fc2ca0c944a3135231aac0b))
* **servers:** add REST console command endpoint for API keys ([df60741](https://github.com/Aelion-Solutions/aelion-cloud/commit/df6074131ecb37cabaa03765c9e0a2a597fbd71a))
* **updater:** add signed release upgrade path and update status endpoint ([132cca2](https://github.com/Aelion-Solutions/aelion-cloud/commit/132cca2b1e16b3e946a2fdd9b82f0297d0e20f9c))
* **updater:** add signed release upgrade path and update status endpoint ([57cc8fb](https://github.com/Aelion-Solutions/aelion-cloud/commit/57cc8fb0ef0ca6b5cbc11296af52187251bd46cc))


### Bug Fixes

* **backend:** align fallback guards and tests with r1-r4 purge and plugin cache semantics ([3249287](https://github.com/Aelion-Solutions/aelion-cloud/commit/3249287c5c93ab728f48c049b80eeeadedc93316))
* **backend:** check ctx cancellation before semaphore select in fan-out loops ([f3385ef](https://github.com/Aelion-Solutions/aelion-cloud/commit/f3385ef25d0fdfd73211fac730251d8d82eefcee))
* **backend:** eliminate rpc timing and race flakes ([1c349fb](https://github.com/Aelion-Solutions/aelion-cloud/commit/1c349fb2ce4fb9a0de1194c379b08a467bc0f6ab))
* **backend:** eliminate rpc timing and race flakes ([6eb7df5](https://github.com/Aelion-Solutions/aelion-cloud/commit/6eb7df502de33388c26606ed2cfdc121d6277a50))
* **backend:** harden group orchestration, bounded workers, timeouts and indexes ([e89350f](https://github.com/Aelion-Solutions/aelion-cloud/commit/e89350f6ae6972d26f21eaeed49c75d9cb1d5e02))
* **backend:** harden group orchestration, bounded workers, timeouts and indexes ([bd69044](https://github.com/Aelion-Solutions/aelion-cloud/commit/bd69044b169d6d0ad41f52527ef70b02c1107b1d))
* **backend:** isolate api-key lookup digest from alert 7 and fix mcp count scan ([3d1a917](https://github.com/Aelion-Solutions/aelion-cloud/commit/3d1a9177d6c257e2d15f72bd266e0fbad3ffadfe))
* **backend:** remove unused selectNodeAndPortForCreate helper ([ec75c65](https://github.com/Aelion-Solutions/aelion-cloud/commit/ec75c650fd23beaa7b33aa61df0db66e7f4ab85e))
* **backend:** resolve codeql alerts and align pagination/mcp test stubs ([11d1a2a](https://github.com/Aelion-Solutions/aelion-cloud/commit/11d1a2a886ceed13a4d5b5749ede8a131204db6a))
* **backend:** sanitize logged identifiers to clear codeql log-injection alerts ([f006fb1](https://github.com/Aelion-Solutions/aelion-cloud/commit/f006fb1ce3ce02e2a266ca7f1b82d0fd47a0b0ea))
* **backend:** satisfy staticcheck and codeql bounds on limit parsing ([ae63d42](https://github.com/Aelion-Solutions/aelion-cloud/commit/ae63d425bec00b0dd71359f96d55b609e6bfbabc))
* **ci:** include frontend workspace in coverage suite for sonarqube ([8f5a99d](https://github.com/Aelion-Solutions/aelion-cloud/commit/8f5a99d724a684aa75306a90a196d6292acd0c72))
* **ci:** include frontend workspace in coverage suite for sonarqube ([0c5abcb](https://github.com/Aelion-Solutions/aelion-cloud/commit/0c5abcb41f9657dc5da84b2b73fc613828e5aab3))
* **config:** require explicit db/redis url in prod and build dev url safely ([ae2ee20](https://github.com/Aelion-Solutions/aelion-cloud/commit/ae2ee207a0f74a8feaea8e91479f0d83e6f5ed62))
* **config:** require explicit db/redis url in prod and build dev url safely ([9aee778](https://github.com/Aelion-Solutions/aelion-cloud/commit/9aee778d9681d629ab9aa2bafd0c6c32728a4e76))
* **daemon:** allow legacy -Xms512M defaults and symlinked SERVERS_PATH roots ([6cbc519](https://github.com/Aelion-Solutions/aelion-cloud/commit/6cbc519fd240ca9476d1b7c4f73940037ad9dd31))
* **daemon:** harden jvm/symlink/sidecar security, log reader, archive safety and flock ([fcb51e6](https://github.com/Aelion-Solutions/aelion-cloud/commit/fcb51e6f572c0a3571abe5d0818103dc68d78ee3))
* **daemon:** harden jvm/symlink/sidecar security, log reader, archive safety and flock ([5224ef6](https://github.com/Aelion-Solutions/aelion-cloud/commit/5224ef62340e704e0439a3415fe87160826fb8b2))
* **daemon:** harden sftp, admin shutdown, provisioner, updater and installer ([74bda57](https://github.com/Aelion-Solutions/aelion-cloud/commit/74bda577785ab2ce5cdc14223d1ccc3aa78afeff))
* **daemon:** harden sftp, admin shutdown, provisioner, updater and installer ([dee308b](https://github.com/Aelion-Solutions/aelion-cloud/commit/dee308bf009f01864dad63d2d4438ae14e9f0ec2))
* **daemon:** make rpc eventQueue close and disconnect idempotent ([c69e704](https://github.com/Aelion-Solutions/aelion-cloud/commit/c69e7040e6cd5bb8e4f3a34f2ea734c05c116ba3))
* **daemon:** make rpc eventQueue close and disconnect idempotent ([3f54024](https://github.com/Aelion-Solutions/aelion-cloud/commit/3f54024c7cf8463e81fd45765d3e0cbb75e8b319))
* **deps:** patch critical CVEs and align renovate commit titles ([b6413cb](https://github.com/Aelion-Solutions/aelion-cloud/commit/b6413cb95191ef41ba901e5ab690828a8230efd0))
* **deps:** patch critical CVEs and align renovate commit titles ([5962ed6](https://github.com/Aelion-Solutions/aelion-cloud/commit/5962ed6e961d5997a229ecca2e19e0013d841cae))
* **fleet:** guard nil receiver, cache path containment, and log sanitization ([d979016](https://github.com/Aelion-Solutions/aelion-cloud/commit/d97901653d2e00c7d9f520235b3eb2bc74980c84))
* **frontend:** avoid self-reference before init in connection-status ([128d4f5](https://github.com/Aelion-Solutions/aelion-cloud/commit/128d4f5d79390ad44d75ca134b11d453abceebd7))
* **frontend:** harden ux safety confirms, stream reconnects, rbac and open-redirect ([cdbb8ed](https://github.com/Aelion-Solutions/aelion-cloud/commit/cdbb8eddda5b36316b3caab28b37aab3b7841373))
* **frontend:** harden ux safety confirms, stream reconnects, rbac and open-redirect ([a9b603a](https://github.com/Aelion-Solutions/aelion-cloud/commit/a9b603ac22aaacc4a12fe47ea6c87f7fd2f643bd))
* **frontend:** resolve sonar reliability bugs, checklist loop, and tail coverage ([87b586b](https://github.com/Aelion-Solutions/aelion-cloud/commit/87b586bf8538482f2c03e477a4693e06e9c6ad8d))
* **frontend:** resolve sonar reliability bugs, checklist loop, and tail coverage ([812fd62](https://github.com/Aelion-Solutions/aelion-cloud/commit/812fd6251985da8c7d7d6213fac1380240157b22))
* **frontend:** resolve SonarQube S8786 regex smells and Wave B visual QA polish ([4f30851](https://github.com/Aelion-Solutions/aelion-cloud/commit/4f30851d525baf705387824bbe94a224ea79f3cc))
* **frontend:** resolve SonarQube S8786 regex smells and Wave B visual QA polish ([1b8d7c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/1b8d7c7a12e450f62e555373b1f58b2f0ebad19f))
* **frontend:** resolve static __dynamic__ route params and fix node disk sliders ([c5fac10](https://github.com/Aelion-Solutions/aelion-cloud/commit/c5fac10c7b4ac754c8e297d94189d11c02b2634a))
* **frontend:** resolve static __dynamic__ route params and fix node disk sliders ([4bb96c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/4bb96c7a70d7809283e11722488908839ffd952c))
* **frontend:** resolve visual qa baseline p0-p2 defects and rpc stream races ([b61b62c](https://github.com/Aelion-Solutions/aelion-cloud/commit/b61b62c13a376f38abd6f94fcafe42bfe48bcc22))
* **frontend:** resolve visual qa baseline p0-p2 defects and rpc stream races ([335794d](https://github.com/Aelion-Solutions/aelion-cloud/commit/335794d93870d698c1784dd9c8ec3e669927453a))
* **frontend:** use while loop in ansi sgr parser to satisfy sonar s2310 ([c5fe8f1](https://github.com/Aelion-Solutions/aelion-cloud/commit/c5fe8f160940df8831a4b29635e065021fb40c7b))
* **frontend:** use while loop in ansi sgr parser to satisfy sonar s2310 ([774095b](https://github.com/Aelion-Solutions/aelion-cloud/commit/774095b57a06530eb2f871609a174c7a56fcaa5b))
* harden runtime races, perf leaks, r1 crash breaker, and r2 aero drain ([8bcd18c](https://github.com/Aelion-Solutions/aelion-cloud/commit/8bcd18c11a1f82146f178c3236e5e2a6fb4baaf0))
* harden runtime races, perf leaks, r1 crash breaker, and r2 aero drain ([d4fb28b](https://github.com/Aelion-Solutions/aelion-cloud/commit/d4fb28b39548da52f35a10ec945ee649799126fd))
* **httpapi:** harden headers, rate-limits, secret redaction, zip limits and dev dx ([cb3b68d](https://github.com/Aelion-Solutions/aelion-cloud/commit/cb3b68d2184b3e5e5371bd68ffd2ce2b186c596f))
* **httpapi:** harden headers, rate-limits, secret redaction, zip limits and dev dx ([3ce5692](https://github.com/Aelion-Solutions/aelion-cloud/commit/3ce5692aeb38c940644c683af68db65bb7d6c76a))
* **httpapi:** use os.Root for template zip ops, sanitize log inputs and fix tests ([82a4756](https://github.com/Aelion-Solutions/aelion-cloud/commit/82a4756fd365cd3fba312d7848a25bad5980889c))
* **nodes:** sanitize logged drain identifiers for codeql ([1671151](https://github.com/Aelion-Solutions/aelion-cloud/commit/167115104d113d761a15a8606e2310de38858d06))
* **quality:** resolve sonar security issues, share updater, and raise coverage ([ccb3688](https://github.com/Aelion-Solutions/aelion-cloud/commit/ccb3688e6b46c96d39c97d2e5ed7a37b5cc3797f))
* **quality:** resolve sonar security issues, share updater, and raise coverage ([cf66a23](https://github.com/Aelion-Solutions/aelion-cloud/commit/cf66a230611006ce4bde221cdd9fb16527789e8e))
* report Linux MemAvailable and preserve booked allocations on node heartbeats ([ab04b4f](https://github.com/Aelion-Solutions/aelion-cloud/commit/ab04b4f69e53b10a3d30b8142deb8aed10f41b3f))
* report Linux MemAvailable and preserve booked allocations on node heartbeats ([391fed5](https://github.com/Aelion-Solutions/aelion-cloud/commit/391fed57c41d52cda5f3baedebc7225a5b5e5358))
* **rpc:** harden reconnect backoff, stream teardown, shutdown and tls ([385e7ad](https://github.com/Aelion-Solutions/aelion-cloud/commit/385e7adfb01bfec5c4d4a0a2c2131b76450c4797))
* **rpc:** harden reconnect backoff, stream teardown, shutdown and tls ([e7325b1](https://github.com/Aelion-Solutions/aelion-cloud/commit/e7325b11df53e31a8a3d4cb31ca714c7fd87f8ea))
* **rpc:** resolve codeql integer/log alerts and stabilize shutdown/reconnect tests ([761969f](https://github.com/Aelion-Solutions/aelion-cloud/commit/761969f8aafc6330a59e71a578fa20e9e5f502e6))
* satisfy staticcheck de morgan and anchor template copy via os.OpenRoot ([cb55d85](https://github.com/Aelion-Solutions/aelion-cloud/commit/cb55d8596a45f06c8f0b637d9092c4390d8d97dc))
* **security:** block offsite file exfil, plugin idor, event leaks and scaler panic ([b296eb3](https://github.com/Aelion-Solutions/aelion-cloud/commit/b296eb3e9dfda3c9239280d7e9247e2b25f96132))
* **security:** block offsite file exfil, plugin idor, event leaks and scaler panic ([a191e82](https://github.com/Aelion-Solutions/aelion-cloud/commit/a191e826e490eb18caa80038f56cd679fcd81b81))
* **security:** harden auth, api-key scoping, rbac and backup restore ([e309f42](https://github.com/Aelion-Solutions/aelion-cloud/commit/e309f42fa7ecb4c428303450152688304ed9f5b9))
* **security:** harden auth, api-key scoping, rbac and backup restore ([0459355](https://github.com/Aelion-Solutions/aelion-cloud/commit/045935571d426b9e2428cd58315f7b2b79e5d472))
* **security:** sanitize logged path and user id ([a106361](https://github.com/Aelion-Solutions/aelion-cloud/commit/a10636130dda16b0df76b1e601099e01dd0cc909))
* **security:** sanitize template paths and log fields for codeql ([9faa486](https://github.com/Aelion-Solutions/aelion-cloud/commit/9faa4866612fb88ad921485ff9c55979a75c1ae6))
* **template:** preserve manifest-only sync files and test status-checker loopback ([8b02c9c](https://github.com/Aelion-Solutions/aelion-cloud/commit/8b02c9c2fc32a9adc81721948a7d5223f3c0116b))
* **templates:** enforce decompression ratio cap inside io.LimitReader ([bb8a6ce](https://github.com/Aelion-Solutions/aelion-cloud/commit/bb8a6ce590a2a2598fdc2323a42ba87adf23ca90))
* **templates:** map spoofed zip header ErrFormat to ZIP_BOMB_DETECTED ([cb8fb6b](https://github.com/Aelion-Solutions/aelion-cloud/commit/cb8fb6bc9d51f8eec52819b0c86529797dad8e8e))
* **updater:** harden archive extraction with os.OpenRoot for CodeQL zipslip ([76bfe2c](https://github.com/Aelion-Solutions/aelion-cloud/commit/76bfe2cca81ddc5b6d2926b0303b1b60c95e0680))

## [0.8.0-nightly.1](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly...v0.8.0-nightly.1) (2026-12-23)


### Features

* initial public release of Aelion Cloud (AGPL-3.0) ([d65fa2b](https://github.com/Aelion-Solutions/aelion-cloud/commit/d65fa2bec774d13b33ed16a7c02875d7f571ecf3))


### Bug Fixes

* **ci:** grant actions:write permission for CLA Assistant workflow rerun ([68aa89d](https://github.com/Aelion-Solutions/aelion-cloud/commit/68aa89d649235e789c655e47d2dda6b979ad7b86))
* **ci:** grant actions:write permission for CLA Assistant workflow rerun ([402ea32](https://github.com/Aelion-Solutions/aelion-cloud/commit/402ea32f5440a00850f7ef1c02e688a03dd80993))
* **ci:** use GITHUB_TOKEN for local CLA status and aelion-bot for remote ledger ([10b485d](https://github.com/Aelion-Solutions/aelion-cloud/commit/10b485d7643c666a5c290f1c089d5b0415d6c178))
* **ci:** use GITHUB_TOKEN for local CLA status and aelion-bot for remote ledger ([e8819f3](https://github.com/Aelion-Solutions/aelion-cloud/commit/e8819f3e3a81e3bb7208bbd29f9d223e278f1a33))

## Nightly Changelog

Automated nightly release notes from `devel` (generated by [release-please](https://github.com/googleapis/release-please)).
