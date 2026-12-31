# Changelog

## [0.8.0-nightly.7](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.6...v0.8.0-nightly.7) (2026-12-31)


### Bug Fixes

* **deps:** update monaco-editor to 0.58 ([#216](https://github.com/Aelion-Solutions/aelion-cloud/issues/216)) ([85cc7ac](https://github.com/Aelion-Solutions/aelion-cloud/commit/85cc7acd7b513561247f7678adcb11e12ab9855a))
* **frontend:** sign in again after signing out without a reload ([#218](https://github.com/Aelion-Solutions/aelion-cloud/issues/218)) ([23301ba](https://github.com/Aelion-Solutions/aelion-cloud/commit/23301bab8a44fc329a2ed773824dd384d3640500))
* **servers:** keep stopped servers stopped when only the panel restarts ([#219](https://github.com/Aelion-Solutions/aelion-cloud/issues/219)) ([d3c7a52](https://github.com/Aelion-Solutions/aelion-cloud/commit/d3c7a5207616b2027112232ffe2e1a2925c79ad7))

## [0.8.0-nightly.6](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.5...v0.8.0-nightly.6) (2026-12-30)


### Features

* install the panel and nodes with one command ([#206](https://github.com/Aelion-Solutions/aelion-cloud/issues/206)) ([fb82360](https://github.com/Aelion-Solutions/aelion-cloud/commit/fb8236059274acc14c8c725dbc3ef9fa27407d3e))
* make the first setup shorter and easier to follow ([#208](https://github.com/Aelion-Solutions/aelion-cloud/issues/208)) ([a4d570c](https://github.com/Aelion-Solutions/aelion-cloud/commit/a4d570c60d4b9511e19304724f7d86ab9f1fb270))


### Bug Fixes

* make a first install from the docs work ([#204](https://github.com/Aelion-Solutions/aelion-cloud/issues/204)) ([5d710a0](https://github.com/Aelion-Solutions/aelion-cloud/commit/5d710a0f36d015919c2fb0c7d8a8a4fab57cc863))
* restart servers after a reboot and smooth out node setup ([#207](https://github.com/Aelion-Solutions/aelion-cloud/issues/207)) ([b0d2a62](https://github.com/Aelion-Solutions/aelion-cloud/commit/b0d2a62213cbb751e4d7269a23df91557d3dce15))

## [0.8.0-nightly.5](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.4...v0.8.0-nightly.5) (2026-12-30)


### Features

* add Aelion LuckPerms to the module list ([#202](https://github.com/Aelion-Solutions/aelion-cloud/issues/202)) ([60fb320](https://github.com/Aelion-Solutions/aelion-cloud/commit/60fb320f908878caacf8cc232a438b82f5560a3c))
* add Aelion Proxy to the module list ([#196](https://github.com/Aelion-Solutions/aelion-cloud/issues/196)) ([c547360](https://github.com/Aelion-Solutions/aelion-cloud/commit/c54736015d7620c026075fce6ab63846a6696976))


### Bug Fixes

* **backend,frontend:** use the new name of the modules repository ([#200](https://github.com/Aelion-Solutions/aelion-cloud/issues/200)) ([d73b7ac](https://github.com/Aelion-Solutions/aelion-cloud/commit/d73b7acb37db78a58c94df18f0dd665253fb33be))
* **frontend:** load server folders when they are opened ([#195](https://github.com/Aelion-Solutions/aelion-cloud/issues/195)) ([13a068d](https://github.com/Aelion-Solutions/aelion-cloud/commit/13a068d5b8050253d41d8a79dc4f8a66c1ba5622))


### Performance Improvements

* **backend:** cache and compress panel files and API answers ([#203](https://github.com/Aelion-Solutions/aelion-cloud/issues/203)) ([3a4c2b8](https://github.com/Aelion-Solutions/aelion-cloud/commit/3a4c2b86a934b0a53165a34deb0db0874e2ec57e))

## [0.8.0-nightly.4](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.3...v0.8.0-nightly.4) (2026-12-29)


### Features

* add Aelion Party to the module list ([#178](https://github.com/Aelion-Solutions/aelion-cloud/issues/178)) ([719080b](https://github.com/Aelion-Solutions/aelion-cloud/commit/719080b13381a414b10255a41519e0225e59be53))
* **backend:** control servers on nodes of other panels ([#187](https://github.com/Aelion-Solutions/aelion-cloud/issues/187)) ([f6d13cb](https://github.com/Aelion-Solutions/aelion-cloud/commit/f6d13cb16ee8866f56760ba87bb778c72636d8d8))
* module lists for templates, groups and servers ([#173](https://github.com/Aelion-Solutions/aelion-cloud/issues/173)) ([30d8dc1](https://github.com/Aelion-Solutions/aelion-cloud/commit/30d8dc1c21099d3f20cb11e83a380ed8837f2791))


### Bug Fixes

* **backend,daemon,frontend:** keep groups running through drains and rollouts ([#189](https://github.com/Aelion-Solutions/aelion-cloud/issues/189)) ([1cfa1c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/1cfa1c76bc22c4c4ab655037acec72b8a7011c28))
* **backend,frontend:** harden panel permissions, sessions and settings ([#188](https://github.com/Aelion-Solutions/aelion-cloud/issues/188)) ([afbd98b](https://github.com/Aelion-Solutions/aelion-cloud/commit/afbd98ba5f1c0a21150e5295c6abbc8d5aa09fb9))
* **backend,frontend:** hide servers without access on node endpoints ([#184](https://github.com/Aelion-Solutions/aelion-cloud/issues/184)) ([b86913d](https://github.com/Aelion-Solutions/aelion-cloud/commit/b86913dd58ae495f8fc3193c8492424589e2ee72))
* **backend,frontend:** honor template allowed nodes and stop error-state edits pausing scaling ([#190](https://github.com/Aelion-Solutions/aelion-cloud/issues/190)) ([5a004c1](https://github.com/Aelion-Solutions/aelion-cloud/commit/5a004c16a43a62fb4ebd07157bd918d0397f9dce))
* **backend,frontend:** keep released groups empty and validate group limits ([#192](https://github.com/Aelion-Solutions/aelion-cloud/issues/192)) ([1f12ee3](https://github.com/Aelion-Solutions/aelion-cloud/commit/1f12ee3cc1aca1a42fbae81ce0db7b33305cfd1c))
* **backend,frontend:** keep sessions alive while the dashboard is open ([#180](https://github.com/Aelion-Solutions/aelion-cloud/issues/180)) ([dc053fe](https://github.com/Aelion-Solutions/aelion-cloud/commit/dc053fe39130f8c4e2156c471460e34afd120504))
* **backend,frontend:** keep the login when the panel does not answer ([#186](https://github.com/Aelion-Solutions/aelion-cloud/issues/186)) ([48ed92d](https://github.com/Aelion-Solutions/aelion-cloud/commit/48ed92d0e7bae62da1614f0249d0d16693f50354))
* **backend,frontend:** keep the session when a token refresh is rate limited ([#175](https://github.com/Aelion-Solutions/aelion-cloud/issues/175)) ([1124fda](https://github.com/Aelion-Solutions/aelion-cloud/commit/1124fdade7efe55067a75707ef4492eeb31db2ef))
* **backend,frontend:** stop live streams from blocking the dashboard ([#183](https://github.com/Aelion-Solutions/aelion-cloud/issues/183)) ([56ee5e3](https://github.com/Aelion-Solutions/aelion-cloud/commit/56ee5e3e1eb96c3ad6f9b23218cfefc72d802adc))
* **backend:** count group servers on nodes of other panels ([#179](https://github.com/Aelion-Solutions/aelion-cloud/issues/179)) ([8a7bf1b](https://github.com/Aelion-Solutions/aelion-cloud/commit/8a7bf1b1a5ef527e6055a67f0dc97f6b22a91d0a))
* **backend:** keep group servers while their node reconnects ([#176](https://github.com/Aelion-Solutions/aelion-cloud/issues/176)) ([f0b533f](https://github.com/Aelion-Solutions/aelion-cloud/commit/f0b533f53b48f50f6c210650c7475d823440d700))
* **backend:** move players off servers that are replaced or restarted ([#193](https://github.com/Aelion-Solutions/aelion-cloud/issues/193)) ([4edeea6](https://github.com/Aelion-Solutions/aelion-cloud/commit/4edeea6413d6d5f6bec67468fa6791ebb444f330))
* **backend:** remove deleted servers from their proxies ([#181](https://github.com/Aelion-Solutions/aelion-cloud/issues/181)) ([17ba27b](https://github.com/Aelion-Solutions/aelion-cloud/commit/17ba27b525c472887eb1ab82bf64746bdbeff43c))
* **backend:** take the per-user lock when invalidating a user's auth ([#191](https://github.com/Aelion-Solutions/aelion-cloud/issues/191)) ([ae6bb86](https://github.com/Aelion-Solutions/aelion-cloud/commit/ae6bb865fdc485a7c85e905be07598c042708e81))

## [0.8.0-nightly.3](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.2...v0.8.0-nightly.3) (2026-12-28)


### Features

* **frontend:** add browser desktop notifications for panel events ([#153](https://github.com/Aelion-Solutions/aelion-cloud/issues/153)) ([fc49434](https://github.com/Aelion-Solutions/aelion-cloud/commit/fc49434bc90cf16c9858b67fc35906cd8d110868))


### Bug Fixes

* **backend,frontend:** register pgx enum arrays, fix user validation, rbac, and editor cleanup ([#163](https://github.com/Aelion-Solutions/aelion-cloud/issues/163)) ([419ef4a](https://github.com/Aelion-Solutions/aelion-cloud/commit/419ef4ac700a4d56d8a23f270075b08c2c51a0fa))
* **daemon:** limit group image cache size and age ([#168](https://github.com/Aelion-Solutions/aelion-cloud/issues/168)) ([e93e17c](https://github.com/Aelion-Solutions/aelion-cloud/commit/e93e17c548a1b1566bd832f7a4320aaf8a47df88))
* **frontend:** replace slash-trim regex with linear scan in file-browser utils ([#164](https://github.com/Aelion-Solutions/aelion-cloud/issues/164)) ([b73081e](https://github.com/Aelion-Solutions/aelion-cloud/commit/b73081ee95488f65a8c0fbd607ab570e87135a8a))

## [0.8.0-nightly.2](https://github.com/Aelion-Solutions/aelion-cloud/compare/v0.8.0-nightly.1...v0.8.0-nightly.2) (2026-12-28)


### Features

* **aero,groups:** enforce fail-closed server readiness gates across fleet routing and rollouts ([#161](https://github.com/Aelion-Solutions/aelion-cloud/issues/161)) ([9f9295c](https://github.com/Aelion-Solutions/aelion-cloud/commit/9f9295c5d837802e61a3d81dafca853dd936b552))
* **backend:** add /mcp, api-key rpc auth, pagination, forgejo/maven plugins and --install-service ([dc43e16](https://github.com/Aelion-Solutions/aelion-cloud/commit/dc43e16dd97505029c66b4807e16a79cc9d53ad2))
* **backend:** add /mcp, api-key rpc auth, pagination, forgejo/maven plugins and --install-service ([de49747](https://github.com/Aelion-Solutions/aelion-cloud/commit/de497476ace4d72cbf024633d6ac0a024862bebd))
* **backend:** add alerting webhooks, historical metrics, prometheus, and cron engine ([b4bbe88](https://github.com/Aelion-Solutions/aelion-cloud/commit/b4bbe886c8851ed3f5d380ff8d80ce5f499f8c65))
* **backend:** add alerting webhooks, historical metrics, prometheus, and cron engine ([ce6d1e8](https://github.com/Aelion-Solutions/aelion-cloud/commit/ce6d1e8344f10a12e3712ccc2d8b61d5c21a4417))
* **backend:** add r1-r4 orchestration, gradual rollout, node drain, and plugin scoping ([36d06b4](https://github.com/Aelion-Solutions/aelion-cloud/commit/36d06b4be2e25c5a9ad7c37d2baed9a2631722d5))
* **backend:** add r1-r4 orchestration, gradual rollout, node drain, and plugin scoping ([beaddb8](https://github.com/Aelion-Solutions/aelion-cloud/commit/beaddb866a58e6402437318d431707b04f6ad513))
* **cloud:** add ha leader locks, fleet metrics, aero state, p2 fixes, and openapi sync ([0324140](https://github.com/Aelion-Solutions/aelion-cloud/commit/0324140efd85779ee103c89ab2aebb42d9876651))
* **cloud:** add ha leader locks, fleet metrics, aero state, p2 fixes, and openapi sync ([1550604](https://github.com/Aelion-Solutions/aelion-cloud/commit/155060486e8fe9f6f688595cda71a7d66b04297c))
* **dashboard:** migrate fleet overview to aelion vantage v2 ([5283cb1](https://github.com/Aelion-Solutions/aelion-cloud/commit/5283cb156d698d79aecf9fce81a6f81ea9a6fc5f))
* **dashboard:** migrate fleet overview to aelion vantage v2 ([27dc486](https://github.com/Aelion-Solutions/aelion-cloud/commit/27dc486e7f2cba3cffbb2b4b73011f4f99363fa8))
* **dialogs:** migrate all dialogs and drawers to vantage ui kit ([5d56ae3](https://github.com/Aelion-Solutions/aelion-cloud/commit/5d56ae3c46ee51e044e1906f0b8f0ddfca222464))
* **dialogs:** migrate all dialogs and drawers to vantage ui kit ([0e7794e](https://github.com/Aelion-Solutions/aelion-cloud/commit/0e7794e4ac25287a1367bbfa75cda06c597066bf))
* **docs:** add light/dark theme parity, theme toggle and client-side search ([0a2e90d](https://github.com/Aelion-Solutions/aelion-cloud/commit/0a2e90d7d3905c4798ffe5745c8b87ac6fcc3539))
* **docs:** add light/dark theme parity, theme toggle and client-side search ([4dc24c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/4dc24c731a8e97e31b52265e77b5142f07e7bd33))
* **fleet:** add remote updater, plugin lifecycle, and graceful drain ([3f67401](https://github.com/Aelion-Solutions/aelion-cloud/commit/3f67401e6aafa9f504af2163915e778c68b1bf3d))
* **fleet:** add remote updater, plugin lifecycle, and graceful drain ([354a8c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/354a8c7673148891bb24c780f0a328c44da27008))
* **frontend:** add cmd-k palette, url tabs, live onboarding, scaling builder and plugin providers ([9109bf4](https://github.com/Aelion-Solutions/aelion-cloud/commit/9109bf4aa3f285ad8d125b1d522372eccd107861))
* **frontend:** add cmd-k palette, url tabs, live onboarding, scaling builder and plugin providers ([b987588](https://github.com/Aelion-Solutions/aelion-cloud/commit/b987588c3cfe8568452b2fa48d87fbabb96a7690))
* **frontend:** add fleet charts, incident strip, ha card, sync polish, and docs ([26520a9](https://github.com/Aelion-Solutions/aelion-cloud/commit/26520a9c86537f4a6b2d249045d53108ee72fad2))
* **frontend:** add fleet charts, incident strip, ha card, sync polish, and docs ([0b08034](https://github.com/Aelion-Solutions/aelion-cloud/commit/0b08034b59d1108d841a2c1e00aa842910a0596f))
* **frontend:** add indexed search, fix updates states, and remove redundant ui clutter ([5ff09bc](https://github.com/Aelion-Solutions/aelion-cloud/commit/5ff09bcb03182e0f1725aed1cc4efeb40efc1eb4))
* **frontend:** add indexed search, fix updates states, and remove redundant ui clutter ([78cb140](https://github.com/Aelion-Solutions/aelion-cloud/commit/78cb14066e093472496528c4bc7e086808728e6f))
* **frontend:** add live players page, console tools, and template drift ui ([c007aab](https://github.com/Aelion-Solutions/aelion-cloud/commit/c007aabac5ca2e8476484a5d4b9881752820ea0f))
* **frontend:** add live players page, console tools, and template drift ui ([edf2030](https://github.com/Aelion-Solutions/aelion-cloud/commit/edf2030ee049c5a813f5b0c6a4814079291208ee))
* **frontend:** add multi-language i18n support and locale overflow verification ([862cf78](https://github.com/Aelion-Solutions/aelion-cloud/commit/862cf78728c0412b6fa8e565fc1ee143e05c4818))
* **frontend:** add multi-language i18n support and locale overflow verification ([e701398](https://github.com/Aelion-Solutions/aelion-cloud/commit/e70139885503a3a58d55ab92f6d016a9d56fc6a1))
* **frontend:** add notifications, schedules, updates, metrics, plugins, and drain ui ([86515a5](https://github.com/Aelion-Solutions/aelion-cloud/commit/86515a58c55a17a2c89a760b45ade530729179a9))
* **frontend:** add notifications, schedules, updates, metrics, plugins, and drain ui ([f36eb6a](https://github.com/Aelion-Solutions/aelion-cloud/commit/f36eb6a1c4762552273e3aac5ac70e965b89f2cb))
* **frontend:** bundle local monaco editor for offline file editing ([f86ddc0](https://github.com/Aelion-Solutions/aelion-cloud/commit/f86ddc0df7aa2b57207e197e75bff88e4c165260))
* **frontend:** bundle local monaco editor for offline file editing ([4141031](https://github.com/Aelion-Solutions/aelion-cloud/commit/414103157fcd634801c44e08c6ffc23550adb927))
* **frontend:** migrate administration onto vantage ui ([d721474](https://github.com/Aelion-Solutions/aelion-cloud/commit/d7214749ec6608d5b438668b44a2d694a6d77a02))
* **frontend:** migrate administration onto vantage ui ([c82cfc3](https://github.com/Aelion-Solutions/aelion-cloud/commit/c82cfc33538f456aadd2b513b6a52a2a168cb956))
* **frontend:** migrate docs to vantage, purge legacy ui/scss, and enforce global lint ([cc5e2a5](https://github.com/Aelion-Solutions/aelion-cloud/commit/cc5e2a5b0d99773b02481bdf2bf2f248102ce921))
* **frontend:** migrate docs to vantage, purge legacy ui/scss, and enforce global lint ([9c9ea6a](https://github.com/Aelion-Solutions/aelion-cloud/commit/9c9ea6a685c520991d9a06c724754727bb820747))
* **frontend:** migrate players and nodes routes onto aelion vantage ([34dfab9](https://github.com/Aelion-Solutions/aelion-cloud/commit/34dfab96d5de21b9f123fbac213dc0582e09b8d6))
* **frontend:** migrate players and nodes routes onto aelion vantage ([b3bd140](https://github.com/Aelion-Solutions/aelion-cloud/commit/b3bd140dee018823fcea6de2a10496111bea7579))
* **frontend:** simplify status text, add list/card toggles, and prune dead code ([27f6e8d](https://github.com/Aelion-Solutions/aelion-cloud/commit/27f6e8dfa2526a2d7b11870d946bc4a8ec099d65))
* **frontend:** simplify status text, add list/card toggles, and prune dead code ([4efcf2b](https://github.com/Aelion-Solutions/aelion-cloud/commit/4efcf2bdabde356055d8e1a8db2a2bda7dbdafc4))
* **frontend:** unify monaco file editor, upgrade file browser and ansi console ([789c6d7](https://github.com/Aelion-Solutions/aelion-cloud/commit/789c6d76cb81211a65020f40899684a1659b0fbb))
* **frontend:** unify monaco file editor, upgrade file browser and ansi console ([208874d](https://github.com/Aelion-Solutions/aelion-cloud/commit/208874d75539151004c71a4805e8d5231b8d79fb))
* **mcp,players,templates:** add mcp parity, live players api, broadcast bridge and template drift ([626e5ad](https://github.com/Aelion-Solutions/aelion-cloud/commit/626e5ad6ced56ba1a18854e244047abfe0d99f7f))
* **mcp,players,templates:** add mcp parity, live players api, broadcast bridge and template drift ([2f6f888](https://github.com/Aelion-Solutions/aelion-cloud/commit/2f6f8885f159d019c238be63d63cde994a323001))
* **ops:** add pure-stdlib systemd sd_notify watchdog for panel and daemon ([1f25961](https://github.com/Aelion-Solutions/aelion-cloud/commit/1f259618dc20cd3f7959979bbc72257e7f8a3e09))
* **ops:** add pure-stdlib systemd sd_notify watchdog for panel and daemon ([ee1442a](https://github.com/Aelion-Solutions/aelion-cloud/commit/ee1442a5ac47a6b74a77b48789406f9fbb9aab63))
* **players:** add same-origin go stdlib player avatar png proxy ([ca7b19a](https://github.com/Aelion-Solutions/aelion-cloud/commit/ca7b19ad60359703916590897fd8cd03e86c399f))
* **players:** add same-origin go stdlib player avatar png proxy ([3b63113](https://github.com/Aelion-Solutions/aelion-cloud/commit/3b63113de5efa874991e08e96b53259c7211afab))
* **plugins:** add stale JAR cleanup, semver sort, and private sources ([9f33477](https://github.com/Aelion-Solutions/aelion-cloud/commit/9f334774a7f311e54f658a0f5a9e05cc1e3e20a9))
* **plugins:** stale JAR cleanup, semver sorting, per-package overrides, and private GitHub plugin sources ([5c83230](https://github.com/Aelion-Solutions/aelion-cloud/commit/5c8323078d290d1f9c9b724bb1beaa307d5d3543))
* **servers:** add REST console command endpoint for API keys ([faf621a](https://github.com/Aelion-Solutions/aelion-cloud/commit/faf621af05ca43ab5fc2ca0c944a3135231aac0b))
* **servers:** add REST console command endpoint for API keys ([df60741](https://github.com/Aelion-Solutions/aelion-cloud/commit/df6074131ecb37cabaa03765c9e0a2a597fbd71a))
* **servers:** migrate servers, deep console, and file browser to vantage v2 ([ed07209](https://github.com/Aelion-Solutions/aelion-cloud/commit/ed07209781891b26e5545b6c0ed4a23d072e2f9e))
* **servers:** migrate servers, deep console, and file browser to vantage v2 ([11608e4](https://github.com/Aelion-Solutions/aelion-cloud/commit/11608e48f093e21426fd3d5c1a6a87bfe8d14464))
* **ui:** add aelion vantage tokens, primitives, formatters, and guardrails ([e19fc88](https://github.com/Aelion-Solutions/aelion-cloud/commit/e19fc888c50c32dc49cfd1790b3c8639f68558eb))
* **ui:** add aelion vantage tokens, primitives, formatters, and guardrails ([e494cde](https://github.com/Aelion-Solutions/aelion-cloud/commit/e494cde119970dc263fe14aa543fd127a8aab14f))
* **ui:** animate tab underline from hover preview to full active label width ([c5cfe89](https://github.com/Aelion-Solutions/aelion-cloud/commit/c5cfe890da4382d3390ed718a4c46c62be11392d))
* **ui:** animate tab underline from hover preview to full active label width ([caeb50d](https://github.com/Aelion-Solutions/aelion-cloud/commit/caeb50d8739ba7ac2b4278f9d0b17586b1f36819))
* **ui:** migrate auth, setup, error routes and shared controls to vantage ([72dfcd8](https://github.com/Aelion-Solutions/aelion-cloud/commit/72dfcd8c2ec2cdfa7a8f8d16152b73402a804392))
* **ui:** migrate auth, setup, error routes and shared controls to vantage ([d5c6f32](https://github.com/Aelion-Solutions/aelion-cloud/commit/d5c6f32e4230fcfd236de01f6b91a0f417010118))
* **ui:** migrate groups, templates, users, account, and shared controls to vantage ([71d6cdf](https://github.com/Aelion-Solutions/aelion-cloud/commit/71d6cdf5727599ec07fd03d81e8caf38eca3ba3e))
* **ui:** migrate groups, templates, users, account, and shared controls to vantage ([74349e5](https://github.com/Aelion-Solutions/aelion-cloud/commit/74349e59e0797f6a0b4b0944715a8f905e128af2))
* **ui:** ship vantage v2 deck kit, console/data/overlay modules, and split-horizon chrome ([50d3e0e](https://github.com/Aelion-Solutions/aelion-cloud/commit/50d3e0e06cdd897a71af84258301416fa798c03b))
* **ui:** ship vantage v2 deck kit, console/data/overlay modules, and split-horizon chrome ([5982d1b](https://github.com/Aelion-Solutions/aelion-cloud/commit/5982d1bfcd60e5a9c5071ee2194ff252ed335c14))
* **ui:** switch typography to barlow, animate horizon nav, and color capacity bars ([424dca4](https://github.com/Aelion-Solutions/aelion-cloud/commit/424dca4b13293ef78c708ac0642a6cf54c709f94))
* **ui:** switch typography to barlow, animate horizon nav, and color capacity bars ([0d6125c](https://github.com/Aelion-Solutions/aelion-cloud/commit/0d6125c0e5b0ded370f697e7c7c2019d3e7a7217))
* **updater:** add signed release upgrade path and update status endpoint ([132cca2](https://github.com/Aelion-Solutions/aelion-cloud/commit/132cca2b1e16b3e946a2fdd9b82f0297d0e20f9c))
* **updater:** add signed release upgrade path and update status endpoint ([57cc8fb](https://github.com/Aelion-Solutions/aelion-cloud/commit/57cc8fb0ef0ca6b5cbc11296af52187251bd46cc))


### Bug Fixes

* **auth:** keep live role db lookup for jwt grantable permissions ([8fe2537](https://github.com/Aelion-Solutions/aelion-cloud/commit/8fe253725f932901683585132a4be6e4b4ba013a))
* **auth:** match queried user id on live lookup and align route test fixtures ([95d0f4d](https://github.com/Aelion-Solutions/aelion-cloud/commit/95d0f4d5daa6a765ba209964502b9d087d4ce0b9))
* **backend,daemon:** fix health active servers, metrics, version info, and log errors ([5a8003d](https://github.com/Aelion-Solutions/aelion-cloud/commit/5a8003deef6e85fd9e06c08db7b7bd0a1218ea3f))
* **backend,daemon:** fix health active servers, metrics, version info, and log errors ([5aa3fb6](https://github.com/Aelion-Solutions/aelion-cloud/commit/5aa3fb698001e35e2617f863b560bcab544372ac))
* **backend,daemon:** harden auth revocation, rpc limits, sftp sandboxing, mcp, and services ([#159](https://github.com/Aelion-Solutions/aelion-cloud/issues/159)) ([899918e](https://github.com/Aelion-Solutions/aelion-cloud/commit/899918eab02bf47cb4c2c2e004040e016efc0eb3))
* **backend:** align fallback guards and tests with r1-r4 purge and plugin cache semantics ([3249287](https://github.com/Aelion-Solutions/aelion-cloud/commit/3249287c5c93ab728f48c049b80eeeadedc93316))
* **backend:** check ctx cancellation before semaphore select in fan-out loops ([f3385ef](https://github.com/Aelion-Solutions/aelion-cloud/commit/f3385ef25d0fdfd73211fac730251d8d82eefcee))
* **backend:** clear stale readiness localJoinable, parse tps arrays, and deflake session sync test ([#162](https://github.com/Aelion-Solutions/aelion-cloud/issues/162)) ([8e341b0](https://github.com/Aelion-Solutions/aelion-cloud/commit/8e341b04cd8730f5f71d0f9d303ae5a715d2766e))
* **backend:** eliminate rpc timing and race flakes ([1c349fb](https://github.com/Aelion-Solutions/aelion-cloud/commit/1c349fb2ce4fb9a0de1194c379b08a467bc0f6ab))
* **backend:** eliminate rpc timing and race flakes ([6eb7df5](https://github.com/Aelion-Solutions/aelion-cloud/commit/6eb7df502de33388c26606ed2cfdc121d6277a50))
* **backend:** harden group orchestration, bounded workers, timeouts and indexes ([e89350f](https://github.com/Aelion-Solutions/aelion-cloud/commit/e89350f6ae6972d26f21eaeed49c75d9cb1d5e02))
* **backend:** harden group orchestration, bounded workers, timeouts and indexes ([bd69044](https://github.com/Aelion-Solutions/aelion-cloud/commit/bd69044b169d6d0ad41f52527ef70b02c1107b1d))
* **backend:** harden ha leader safety, job scheduling, orchestration, and resource bounds ([#158](https://github.com/Aelion-Solutions/aelion-cloud/issues/158)) ([3de198e](https://github.com/Aelion-Solutions/aelion-cloud/commit/3de198ee8e5c6f4b6837470667493f827b355d59))
* **backend:** isolate api-key lookup digest from alert 7 and fix mcp count scan ([3d1a917](https://github.com/Aelion-Solutions/aelion-cloud/commit/3d1a9177d6c257e2d15f72bd266e0fbad3ffadfe))
* **backend:** populate node security registration fields in protobuf mapping ([ffedc72](https://github.com/Aelion-Solutions/aelion-cloud/commit/ffedc72de1611f0c5ccce0558d9643272ae3dc68))
* **backend:** populate node security registration fields in protobuf mapping ([9260bcf](https://github.com/Aelion-Solutions/aelion-cloud/commit/9260bcf0ed86e208d681bc73166f23ad87e64840))
* **backend:** remove unused selectNodeAndPortForCreate helper ([ec75c65](https://github.com/Aelion-Solutions/aelion-cloud/commit/ec75c650fd23beaa7b33aa61df0db66e7f4ab85e))
* **backend:** resolve codeql alerts and align pagination/mcp test stubs ([11d1a2a](https://github.com/Aelion-Solutions/aelion-cloud/commit/11d1a2a886ceed13a4d5b5749ede8a131204db6a))
* **backend:** sanitize logged identifiers to clear codeql log-injection alerts ([f006fb1](https://github.com/Aelion-Solutions/aelion-cloud/commit/f006fb1ce3ce02e2a266ca7f1b82d0fd47a0b0ea))
* **backend:** satisfy staticcheck and codeql bounds on limit parsing ([ae63d42](https://github.com/Aelion-Solutions/aelion-cloud/commit/ae63d425bec00b0dd71359f96d55b609e6bfbabc))
* **backend:** scope aero api rate limits per token and support configurable panel bind host ([#160](https://github.com/Aelion-Solutions/aelion-cloud/issues/160)) ([4f096f7](https://github.com/Aelion-Solutions/aelion-cloud/commit/4f096f79407105e40f140e22f53060ca15ce44df))
* **ci:** include frontend workspace in coverage suite for sonarqube ([8f5a99d](https://github.com/Aelion-Solutions/aelion-cloud/commit/8f5a99d724a684aa75306a90a196d6292acd0c72))
* **ci:** include frontend workspace in coverage suite for sonarqube ([0c5abcb](https://github.com/Aelion-Solutions/aelion-cloud/commit/0c5abcb41f9657dc5da84b2b73fc613828e5aab3))
* **config:** require explicit db/redis url in prod and build dev url safely ([ae2ee20](https://github.com/Aelion-Solutions/aelion-cloud/commit/ae2ee207a0f74a8feaea8e91479f0d83e6f5ed62))
* **config:** require explicit db/redis url in prod and build dev url safely ([9aee778](https://github.com/Aelion-Solutions/aelion-cloud/commit/9aee778d9681d629ab9aa2bafd0c6c32728a4e76))
* **daemon,updater:** harden process lifecycle, snapshots, sftp, and update rollbacks ([#155](https://github.com/Aelion-Solutions/aelion-cloud/issues/155)) ([0652e08](https://github.com/Aelion-Solutions/aelion-cloud/commit/0652e08ccdc43518cae2eaaee0b0078023169547))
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
* **frontend,backend:** classify multi-line console warn/error logs and remove unused symbols ([1206b1b](https://github.com/Aelion-Solutions/aelion-cloud/commit/1206b1bf45cf4fa747cfdafafcf7629981d7b5b2))
* **frontend:** align players rbac permission and polish wave e ui ([08b931c](https://github.com/Aelion-Solutions/aelion-cloud/commit/08b931c434f68b9b1f13b540f11311a783e9770a))
* **frontend:** align players rbac permission and polish wave e ui ([8c1d704](https://github.com/Aelion-Solutions/aelion-cloud/commit/8c1d704819d18c81e5f72d5487d170a2c0a113ac))
* **frontend:** avoid self-reference before init in connection-status ([128d4f5](https://github.com/Aelion-Solutions/aelion-cloud/commit/128d4f5d79390ad44d75ca134b11d453abceebd7))
* **frontend:** harden ux safety confirms, stream reconnects, rbac and open-redirect ([cdbb8ed](https://github.com/Aelion-Solutions/aelion-cloud/commit/cdbb8eddda5b36316b3caab28b37aab3b7841373))
* **frontend:** harden ux safety confirms, stream reconnects, rbac and open-redirect ([a9b603a](https://github.com/Aelion-Solutions/aelion-cloud/commit/a9b603ac22aaacc4a12fe47ea6c87f7fd2f643bd))
* **frontend:** resolve auth cache leaks, broken routes, console issues, and i18n bugs ([#157](https://github.com/Aelion-Solutions/aelion-cloud/issues/157)) ([96012ae](https://github.com/Aelion-Solutions/aelion-cloud/commit/96012ae318dfb39ee295d03b02f2089bcf3a09ab))
* **frontend:** resolve sonar reliability bugs, checklist loop, and tail coverage ([87b586b](https://github.com/Aelion-Solutions/aelion-cloud/commit/87b586bf8538482f2c03e477a4693e06e9c6ad8d))
* **frontend:** resolve sonar reliability bugs, checklist loop, and tail coverage ([812fd62](https://github.com/Aelion-Solutions/aelion-cloud/commit/812fd6251985da8c7d7d6213fac1380240157b22))
* **frontend:** resolve SonarQube S8786 regex smells and Wave B visual QA polish ([4f30851](https://github.com/Aelion-Solutions/aelion-cloud/commit/4f30851d525baf705387824bbe94a224ea79f3cc))
* **frontend:** resolve SonarQube S8786 regex smells and Wave B visual QA polish ([1b8d7c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/1b8d7c7a12e450f62e555373b1f58b2f0ebad19f))
* **frontend:** resolve static __dynamic__ route params and fix node disk sliders ([c5fac10](https://github.com/Aelion-Solutions/aelion-cloud/commit/c5fac10c7b4ac754c8e297d94189d11c02b2634a))
* **frontend:** resolve static __dynamic__ route params and fix node disk sliders ([4bb96c7](https://github.com/Aelion-Solutions/aelion-cloud/commit/4bb96c7a70d7809283e11722488908839ffd952c))
* **frontend:** resolve visual qa baseline p0-p2 defects and rpc stream races ([b61b62c](https://github.com/Aelion-Solutions/aelion-cloud/commit/b61b62c13a376f38abd6f94fcafe42bfe48bcc22))
* **frontend:** resolve visual qa baseline p0-p2 defects and rpc stream races ([335794d](https://github.com/Aelion-Solutions/aelion-cloud/commit/335794d93870d698c1784dd9c8ec3e669927453a))
* **frontend:** resolve Wave F6 Visual QA defects and SonarQube issues ([b62cf1e](https://github.com/Aelion-Solutions/aelion-cloud/commit/b62cf1e4dd238474ed1781e586200d803916248a))
* **frontend:** resolve Wave F6 Visual QA defects and SonarQube issues ([9f9eed3](https://github.com/Aelion-Solutions/aelion-cloud/commit/9f9eed3c88eef3ce7d925404e03c82e745ccf32b))
* **frontend:** simplify monaco tokenizer regexes and use https example url ([c100a06](https://github.com/Aelion-Solutions/aelion-cloud/commit/c100a06919f25788fa1fd239623191869077da00))
* **frontend:** simplify monaco tokenizer regexes and use https example url ([da8d551](https://github.com/Aelion-Solutions/aelion-cloud/commit/da8d5519fbfaee48c32edc95ae062d43dbb4cfe9))
* **frontend:** use while loop in ansi sgr parser to satisfy sonar s2310 ([c5fe8f1](https://github.com/Aelion-Solutions/aelion-cloud/commit/c5fe8f160940df8831a4b29635e065021fb40c7b))
* **frontend:** use while loop in ansi sgr parser to satisfy sonar s2310 ([774095b](https://github.com/Aelion-Solutions/aelion-cloud/commit/774095b57a06530eb2f871609a174c7a56fcaa5b))
* **groups,servers:** reset players on stop, add release route, fix 400s ([0db7b6c](https://github.com/Aelion-Solutions/aelion-cloud/commit/0db7b6cd9e8cfa3037b0b32c0cb8ec6a56af70d5))
* **groups,servers:** reset players on stop, add release route, fix template 400s ([312de3c](https://github.com/Aelion-Solutions/aelion-cloud/commit/312de3caed9f2ebabc51e83235cf8d92315387d4))
* harden runtime races, perf leaks, r1 crash breaker, and r2 aero drain ([8bcd18c](https://github.com/Aelion-Solutions/aelion-cloud/commit/8bcd18c11a1f82146f178c3236e5e2a6fb4baaf0))
* harden runtime races, perf leaks, r1 crash breaker, and r2 aero drain ([d4fb28b](https://github.com/Aelion-Solutions/aelion-cloud/commit/d4fb28b39548da52f35a10ec945ee649799126fd))
* **ha:** resolve golangci-lint errcheck and staticcheck SA1012 warnings ([59d4555](https://github.com/Aelion-Solutions/aelion-cloud/commit/59d4555faa222b71e0d155b3ef7429a8beb3f874))
* **httpapi:** harden headers, rate-limits, secret redaction, zip limits and dev dx ([cb3b68d](https://github.com/Aelion-Solutions/aelion-cloud/commit/cb3b68d2184b3e5e5371bd68ffd2ce2b186c596f))
* **httpapi:** harden headers, rate-limits, secret redaction, zip limits and dev dx ([3ce5692](https://github.com/Aelion-Solutions/aelion-cloud/commit/3ce5692aeb38c940644c683af68db65bb7d6c76a))
* **httpapi:** use os.Root for template zip ops, sanitize log inputs and fix tests ([82a4756](https://github.com/Aelion-Solutions/aelion-cloud/commit/82a4756fd365cd3fba312d7848a25bad5980889c))
* **metrics,docs:** register fleet metrics route directly and shorten observability badge ([5ed9427](https://github.com/Aelion-Solutions/aelion-cloud/commit/5ed9427dd0c2f221f0d0aa0cbf482730976f3dd6))
* **metrics,docs:** register fleet metrics route directly and shorten observability badge ([4661dd2](https://github.com/Aelion-Solutions/aelion-cloud/commit/4661dd26ab828ab400ccce27149f314fc79d6fb8))
* **nodes:** sanitize logged drain identifiers for codeql ([1671151](https://github.com/Aelion-Solutions/aelion-cloud/commit/167115104d113d761a15a8606e2310de38858d06))
* **ops,ci:** repair docker configs, release pipelines, openapi packaging, and ci caching ([#156](https://github.com/Aelion-Solutions/aelion-cloud/issues/156)) ([c0ac812](https://github.com/Aelion-Solutions/aelion-cloud/commit/c0ac812023d5f98230586f368f678424b3c1eee5))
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
* **security:** harden daemon args, file ops, updater, templates, css sanitizer, and csp ([8865f7b](https://github.com/Aelion-Solutions/aelion-cloud/commit/8865f7b11f3ddb91bc94e283759d1a19cec5fadb))
* **security:** harden daemon args, file ops, updater, templates, css sanitizer, and csp ([97ee3ca](https://github.com/Aelion-Solutions/aelion-cloud/commit/97ee3cad9d32a5b4ba8e6fc2af97dd6ba1e3803a))
* **security:** harden rbac, api keys, 2fa, streams, cors, and plugin env access ([6c04728](https://github.com/Aelion-Solutions/aelion-cloud/commit/6c047287bcb561afccd9809c49647458a0f607fc))
* **security:** harden rbac, api keys, 2fa, streams, cors, and plugin env access ([2a80d8d](https://github.com/Aelion-Solutions/aelion-cloud/commit/2a80d8ddadee1c992f49f4952280e40eefe5228d))
* **security:** sanitize logged path and user id ([a106361](https://github.com/Aelion-Solutions/aelion-cloud/commit/a10636130dda16b0df76b1e601099e01dd0cc909))
* **security:** sanitize template paths and log fields for codeql ([9faa486](https://github.com/Aelion-Solutions/aelion-cloud/commit/9faa4866612fb88ad921485ff9c55979a75c1ae6))
* **template:** preserve manifest-only sync files and test status-checker loopback ([8b02c9c](https://github.com/Aelion-Solutions/aelion-cloud/commit/8b02c9c2fc32a9adc81721948a7d5223f3c0116b))
* **templates:** enforce decompression ratio cap inside io.LimitReader ([bb8a6ce](https://github.com/Aelion-Solutions/aelion-cloud/commit/bb8a6ce590a2a2598fdc2323a42ba87adf23ca90))
* **templates:** map spoofed zip header ErrFormat to ZIP_BOMB_DETECTED ([cb8fb6b](https://github.com/Aelion-Solutions/aelion-cloud/commit/cb8fb6bc9d51f8eec52819b0c86529797dad8e8e))
* **topology:** sanitize proxy sync log fields for codeql ([2996960](https://github.com/Aelion-Solutions/aelion-cloud/commit/2996960470c8659548dcbb298c35df3e2d432eec))
* **ui:** guard document.fonts readiness without boolean promise check ([4f48436](https://github.com/Aelion-Solutions/aelion-cloud/commit/4f484360f1b4a88ed9236fadbe3313bc809288c4))
* **ui:** guard document.fonts readiness without boolean promise check ([02f1367](https://github.com/Aelion-Solutions/aelion-cloud/commit/02f13674dbfaf67e9d68310c6c634d05300c0c51))
* **ui:** use linear token matching in vantage eslint rules ([f0db4fd](https://github.com/Aelion-Solutions/aelion-cloud/commit/f0db4fd92ac71bbcf5126df12fddfe3ab26ab0f9))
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
