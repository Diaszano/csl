## [1.1.0](https://github.com/Diaszano/csl/compare/v1.0.0...v1.1.0) (2026-12-30)

### Features

* adopt the gocore standard and add the GitHub Pages site ([#5](https://github.com/Diaszano/csl/issues/5)) ([9b61ad9](https://github.com/Diaszano/csl/commit/9b61ad9481c5d0d8bed1ee36e699f4b79040597c))

### Bug Fixes

* **deps:** bump the go group across 1 directory with 3 updates ([#6](https://github.com/Diaszano/csl/issues/6)) ([69d9254](https://github.com/Diaszano/csl/commit/69d9254015177434f1a980f4e320c83cf5cae1ae))

## 1.0.0 (2026-12-17)

### Features

* add csl render binary ([94cd8ba](https://github.com/Diaszano/csl/commit/94cd8ba44720aea9d5af3ce9a6cd117676719e35))
* **app:** add presets, themes and render pipeline with golden tests ([996f367](https://github.com/Diaszano/csl/commit/996f3673fc703aad8368eb8221fe0ea27c45de7e))
* **cache:** add atomic file cache with pruning ([7c1b71c](https://github.com/Diaszano/csl/commit/7c1b71ce009fe4baed00b47dc395bd0e672951ce))
* **cli:** add a checksum to shared designs (csl2) ([2f8a6c0](https://github.com/Diaszano/csl/commit/2f8a6c06179cd3fe215c54b7517cd4fef1d2d2b8))
* **cli:** add csl edit ([0d7ec11](https://github.com/Diaszano/csl/commit/0d7ec1150704c52a335c4f46250147647b456a92))
* **cli:** add doctor ([0c5bcda](https://github.com/Diaszano/csl/commit/0c5bcdae9fd07dab385d6fe5e62168cba23ad054))
* **cli:** add export and import of shareable designs ([f17c205](https://github.com/Diaszano/csl/commit/f17c20500d7e353001afc7fe0443ba4aff3f6ecf))
* **cli:** add init, preview, themes, presets and version ([955d5dd](https://github.com/Diaszano/csl/commit/955d5dd968f0cc47c4f4c172d92cacef6774addd))
* **cli:** add install and uninstall ([8fca7db](https://github.com/Diaszano/csl/commit/8fca7db0b4f9f7b67ec71bb4b8ba19f897dd5f88))
* **config:** add TOML schema, defaults and path resolution ([c48abb1](https://github.com/Diaszano/csl/commit/c48abb154d7402d10885dbaffb67f4b604d65693))
* **config:** encode config back to TOML ([31fa5ec](https://github.com/Diaszano/csl/commit/31fa5ecea4f4b9aee6c2cff3ebc7ceaaeb6dc66f))
* **gitinfo:** compute status with cache, timeout and refresher ([1ba93ac](https://github.com/Diaszano/csl/commit/1ba93ac5a548599942ceb8e36f189fd6d5e2d7c2))
* **gitinfo:** find repo, read HEAD and parse porcelain status ([89ed8c7](https://github.com/Diaszano/csl/commit/89ed8c70fde009b7873ff9750da73026d816d110))
* **git:** show the stash count in the git segment ([3419bc1](https://github.com/Diaszano/csl/commit/3419bc154a0764dd64327f900fdd52d48ed4722b))
* **input:** add tolerant session decoder ([0f8f6bd](https://github.com/Diaszano/csl/commit/0f8f6bd01921dc43ec891b7805d02e99f72355b6))
* **install:** hint refresh interval for rotator and time ([070e4f8](https://github.com/Diaszano/csl/commit/070e4f857488ee61049508e2d72478f3512bb39b))
* render git segment with cached status ([aa43940](https://github.com/Diaszano/csl/commit/aa4394049518a60db7352e5f140800317832f264))
* **render:** add span layout, width fitting and ANSI writer ([8c5fecb](https://github.com/Diaszano/csl/commit/8c5fecb95cbe1330827bbe21e54f61471f48f5ed))
* **segment:** add added_dirs, prompt_cache, host, user, os, rotator ([1a0ea1e](https://github.com/Diaszano/csl/commit/1a0ea1e0a0e83dc186a08bb7603ec035f14a715a))
* **segment:** add identity segments ([050798c](https://github.com/Diaszano/csl/commit/050798c2b402baf6e7964cb514b73ea1d1088ea4))
* **segment:** add numeric segments ([a8773aa](https://github.com/Diaszano/csl/commit/a8773aa2fbca2fc303cc8bbd3df3720a40bc16c6))
* **segment:** add segment engine, conditions and utility segments ([14322aa](https://github.com/Diaszano/csl/commit/14322aa0e32d9f5d37ec16c316791f5cd391bb09))
* **settings:** merge statusLine into settings.json preserving order ([36b7423](https://github.com/Diaszano/csl/commit/36b7423c7ef556972dc4fedd8137656f29af2d90))
* **theme:** add colors, styles and color mode detection ([43ad877](https://github.com/Diaszano/csl/commit/43ad87768e689f5947e9556ac07a98651a7cb5c3))
* **tui:** add builder model with navigation and live preview ([b737ee6](https://github.com/Diaszano/csl/commit/b737ee671e32f62ff8323c37769391c2d812aeca))
* **tui:** edit segment fields with a color picker ([ad9009b](https://github.com/Diaszano/csl/commit/ad9009b4d1ff77638b2f9d4098c246b8cf52b427))

### Bug Fixes

* **cli:** check the user settings once when run from home ([4f719cb](https://github.com/Diaszano/csl/commit/4f719cbcf0b823dca73ccdfc6d4fa6e0997eaff2))
* **cli:** keep statusLine options and skip no-op installs ([9807454](https://github.com/Diaszano/csl/commit/980745403c6d709da666ea0f99a8be4648a01efa))
* **cli:** keep symlinks and backups, accept flags after import string ([3d83e17](https://github.com/Diaszano/csl/commit/3d83e1727f3e699462198f06f1b6acce2426b3f1))
* **cli:** record the stable Homebrew bin path on install ([3a73e9c](https://github.com/Diaszano/csl/commit/3a73e9ced8c65981ff662d0b3bec4a140306b5f5))
* **cli:** write configs atomically and keep older import backups ([45a7c70](https://github.com/Diaszano/csl/commit/45a7c7053e172f00bb404e3255ed5e85f531f6be))
* **git:** harden the built-in status against odd repos ([bb8c1d7](https://github.com/Diaszano/csl/commit/bb8c1d77dbe2dc498e51838fc6fce8cab9d464f0))
* **gitinfo:** bound timeouts, stop respawning and prune only csl files ([4e220a2](https://github.com/Diaszano/csl/commit/4e220a234499d8abd0715f5b2395d4cb2ef8c3b7))
* harden bench gate, windows home and brew quarantine ([d392b75](https://github.com/Diaszano/csl/commit/d392b759e4331e8a95e1b247fcaad95d0127eb8d))
* **release:** allow runs without a homebrew tap token ([4520c37](https://github.com/Diaszano/csl/commit/4520c37a972c2370b2ede0a03d4a01f937867ea6))
* **render:** drop decor before content and cut on graphemes ([9b30aa2](https://github.com/Diaszano/csl/commit/9b30aa21f8a66ddcffef456c3072c027caf0abb6))
* **segment:** strip Unicode format characters from input text ([d1dfab6](https://github.com/Diaszano/csl/commit/d1dfab6fb110bbf923e7af724e6c27d16aa50bd7))
* **settings:** quote the statusLine command safely for a shell ([ce7b0cd](https://github.com/Diaszano/csl/commit/ce7b0cd9b1a683f326e74d3e00bf5f40e8db4fe8))
* **tui:** keep zero values, backups and edits; fix list highlight ([116b85d](https://github.com/Diaszano/csl/commit/116b85d290b22cd2c5e645039c6806fcd7d23df1))
* **tui:** typed hex colors, ctrl+c in sub-modes, rune backspace ([05d8f1f](https://github.com/Diaszano/csl/commit/05d8f1fe6e07dde72d2e433d58c2a308bfd04013)), references [#112233](https://github.com/Diaszano/csl/issues/112233)

### Performance Improvements

* **git:** replace the go-git porcelain fallback with a slim reader ([3098ff2](https://github.com/Diaszano/csl/commit/3098ff20ac64a27f9aa2f709aaa478fd5032dafe))
