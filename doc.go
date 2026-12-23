// Package glot translates messages, such as API errors and emails, into the
// reader's language. It has no third-party dependencies.
//
// [Load] reads one file per locale from one or more file systems, later ones
// overriding earlier ones. Messages have named placeholders, "{name}", and
// plural forms that follow the CLDR cardinal rules of every language.
// [Bundle.For] picks the locale for an Accept-Language value without ever
// serving another script, so that zh-TW readers do not get Simplified
// Chinese, and [Localizer.T] renders a message.
//
// [Bundle.Middleware] puts a localizer into each request's context.
// Translations for veto's reasons and trans's messages are loaded by default,
// and [Bundle.Translate] plugs a bundle into github.com/luminyra/trans.
// [Bundle.Check] and [Bundle.Require] find missing translations in CI,
// Options.OnMissing reports them at run time, and a [Reloader] loads changed
// files while the program runs.
package glot
