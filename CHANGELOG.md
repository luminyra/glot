# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `Load` reads one message file per locale from `fs.FS` sources, later ones overriding earlier ones, with named placeholders and plural tables.
- CLDR 49 cardinal plural rules for all languages.
- `Bundle.For` matches `Accept-Language` without ever serving another script, with Chinese script inference.
- `Localizer.T` and `Lookup`, context helpers, `net/http` middleware and `Bundle.Translate` for `github.com/luminyra/trans`.
- `Bundle.Check` for missing and extra keys, placeholder mismatches and missing plural forms.
- `Reloader` with `Reload` and `Run`.
- `Builtin` translations in `en` and `zh-CN` for veto's reasons and trans's codes.
