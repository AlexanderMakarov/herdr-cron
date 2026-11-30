# Changelog

## [0.3.0](https://github.com/huketo/herdr-cron/compare/v0.2.4...v0.3.0) (2026-11-30)


### Features

* **runner:** prompt an agent already open in a Herdr pane ([#37](https://github.com/huketo/herdr-cron/issues/37)) ([4ddbc73](https://github.com/huketo/herdr-cron/commit/4ddbc73778c45522e0abc9c61cae435284359e8f))
* **tui:** add a new-job form, opened from a Herdr key ([#34](https://github.com/huketo/herdr-cron/issues/34)) ([688500d](https://github.com/huketo/herdr-cron/commit/688500d5d0ace7769ca514334965d3fa0c4ef06c))
* **tui:** edit a job with e, writing only the fields that changed ([#36](https://github.com/huketo/herdr-cron/issues/36)) ([feacd40](https://github.com/huketo/herdr-cron/commit/feacd40a18d81638e4e3aad2576f6a1fbfbf2b72))
* **tui:** sort the job list by next run, toggled with s ([#35](https://github.com/huketo/herdr-cron/issues/35)) ([936f099](https://github.com/huketo/herdr-cron/commit/936f09905f0a139947d0c09825fb323499661b4d))


### Bug fixes

* **config:** write jobs.yaml in block style when a job is added ([#33](https://github.com/huketo/herdr-cron/issues/33)) ([b5b3db6](https://github.com/huketo/herdr-cron/commit/b5b3db6792470cf633c8dc0c0fea740da44cd0ad))
* **tui:** bind the enable/disable toggle to the space key's v2 name ([#32](https://github.com/huketo/herdr-cron/issues/32)) ([bc3eda1](https://github.com/huketo/herdr-cron/commit/bc3eda12694e7f002bc56d8b4e34daa954f2b80d))

## [0.2.4](https://github.com/huketo/herdr-cron/compare/v0.2.3...v0.2.4) (2026-10-20)


### Bug fixes

* **tui:** delete the cursor job with d from the job list ([#26](https://github.com/huketo/herdr-cron/issues/26)) ([397c0b1](https://github.com/huketo/herdr-cron/commit/397c0b16367a5392e3575e5edc19b3270cdf4735))

## [0.2.3](https://github.com/huketo/herdr-cron/compare/v0.2.2...v0.2.3) (2026-09-18)


### Bug fixes

* **daemon:** compare wall clocks when detecting suspend ([#22](https://github.com/huketo/herdr-cron/issues/22)) ([ce767e8](https://github.com/huketo/herdr-cron/commit/ce767e8aeb366766902728773d89a6bd4e19cfa8))

## [0.2.2](https://github.com/huketo/herdr-cron/compare/v0.2.1...v0.2.2) (2026-09-03)


### Documentation

* **skill:** warn that manual runs spend the daily cap ([#16](https://github.com/huketo/herdr-cron/issues/16)) ([089ec08](https://github.com/huketo/herdr-cron/commit/089ec0814fda04d1004d98c5c3c54d5c69ad9b21))

## [0.2.1](https://github.com/huketo/herdr-cron/compare/v0.2.0...v0.2.1) (2026-09-03)


### Bug fixes

* **daemon:** attribute runs to their occurrence and start the heartbeat first ([#14](https://github.com/huketo/herdr-cron/issues/14)) ([51d0956](https://github.com/huketo/herdr-cron/commit/51d0956f379d75ebbd1a660777a3b810e988377d))

## [0.2.0](https://github.com/huketo/herdr-cron/compare/v0.1.3...v0.2.0) (2026-09-03)


### Features

* schedule one-shot jobs at an exact instant with a recorded lifecycle ([#10](https://github.com/huketo/herdr-cron/issues/10)) ([84117f6](https://github.com/huketo/herdr-cron/commit/84117f6ad46b9e92619bf8e0435866684a8f610f)), closes [#9](https://github.com/huketo/herdr-cron/issues/9)


### Documentation

* **ci:** record why release-PR checks never run ([#7](https://github.com/huketo/herdr-cron/issues/7)) ([0faa2d3](https://github.com/huketo/herdr-cron/commit/0faa2d32c1e623a7b5bfcc9cf4832ad6e3ccd07b))
* record the main-branch ruleset as ADR-0005 ([#11](https://github.com/huketo/herdr-cron/issues/11)) ([eb986c9](https://github.com/huketo/herdr-cron/commit/eb986c99f46818b008ddcb2f8bdf4c49f7555f1c))

## [0.1.3](https://github.com/huketo/herdr-cron/compare/v0.1.2...v0.1.3) (2026-09-02)


### Bug fixes

* **tui:** size panes per screen so every pane scrolls ([#5](https://github.com/huketo/herdr-cron/issues/5)) ([2d594b8](https://github.com/huketo/herdr-cron/commit/2d594b858ad63698579204b17e166c2ab2ec9b02))

## [0.1.2](https://github.com/huketo/herdr-cron/compare/v0.1.1...v0.1.2) (2026-09-02)


### Bug fixes

* **cli:** report the real daemon state in job list ([0adad63](https://github.com/huketo/herdr-cron/commit/0adad63290c63ac5894b32c17d15383f3d85f85e))

## [0.1.1](https://github.com/huketo/herdr-cron/compare/v0.1.0...v0.1.1) (2026-09-02)


### Bug fixes

* **paths:** stop HERDR_PLUGIN_STATE_DIR from splitting the state root ([1b446ec](https://github.com/huketo/herdr-cron/commit/1b446ecbd866128b65985a2824f1ee55c8a68637))

## 0.1.0 (2026-09-02)


### Features

* schedule automated work for coding agents ([f875d26](https://github.com/huketo/herdr-cron/commit/f875d26fd30d9067232f852e2e4879b955e9a807))


### Documentation

* **plugin:** keep the version comments true after a release ([418addf](https://github.com/huketo/herdr-cron/commit/418addfd589e78b24470aa296056b8e634e9441f))
