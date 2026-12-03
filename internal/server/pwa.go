package server

import "net/http"

// pwaHeaders sets the headers of the installable app's special files.
//
//   - sw.js (the service worker) must be revalidated on every load so an
//     update is picked up at once, and is allowed to control the whole
//     origin. Same origin + 'self' script and worker sources keep it inside
//     the strict CSP; the CSP header of its own response applies to it.
//   - offline.html is the fallback page the worker serves without network.
//   - manifest.webmanifest needs its registered media type.
func pwaHeaders(name string, h http.Header) {
	switch name {
	case "sw.js":
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		h.Set("Cache-Control", "no-cache, max-age=0")
		h.Set("Service-Worker-Allowed", "/")
	case "offline.html":
		h.Set("Cache-Control", "no-cache")
	case "manifest.webmanifest":
		h.Set("Content-Type", "application/manifest+json")
		h.Set("Cache-Control", "no-cache")
	}
}
