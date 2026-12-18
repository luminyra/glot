# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2026-12-18

Released as `v0.1.1`.

### Fixed

- `Missing.Key` is cut at a character boundary, so a long key with multi-byte characters is no longer reported as invalid UTF-8.

## [0.1.0] - 2026-12-14

Released as `v0.1.0`.

### Added

- `Load` reads one message file per locale from `fs.FS` sources, later ones overriding earlier ones, with named placeholders and plural tables.
- CLDR 49 cardinal plural rules for all languages.
- `Bundle.For` matches `Accept-Language` without ever serving another script, with Chinese script inference.
- `Localizer.T` and `Lookup`, context helpers, `net/http` middleware and `Bundle.Translate` for `github.com/luminyra/trans`.
- `Bundle.Check` for missing and extra keys, placeholder mismatches and missing plural forms.
- `Reloader` with `Reload` and `Run`.
- Translations in `en` and `zh-CN` of veto's reasons and trans's codes and messages, including the reasons of its gateway's binding errors, loaded by default; `Options.NoBuiltin` turns them off.
- `Options.OnMissing` reports missing translations and parameters, once each and bounded; the default logs a warning.
- `Bundle.Require` checks that every locale translates a set of keys with their parameters.
