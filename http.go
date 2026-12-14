package glot

import (
	"net/http"
	"strings"
)

// Middleware puts the localizer for the request's Accept-Language header
// into its context, where [FromContext] finds it, and adds Vary:
// Accept-Language to the response.
func (b *Bundle) Middleware(next http.Handler) http.Handler {
	return localize(func() *Bundle { return b }, next)
}

func localize(bundle func() *Bundle, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addVary(w.Header())
		var header string
		if values := r.Header["Accept-Language"]; len(values) > 0 {
			header = values[0]
			if len(values) > 1 {
				header = strings.Join(values, ",")
			}
		}
		next.ServeHTTP(w, r.WithContext(NewContext(r.Context(), bundle().For(header))))
	})
}

func addVary(h http.Header) {
	for _, value := range h["Vary"] {
		for name := range strings.SplitSeq(value, ",") {
			if strings.EqualFold(strings.TrimSpace(name), "Accept-Language") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Language")
}
