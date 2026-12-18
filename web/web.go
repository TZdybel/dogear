// Package web holds the HTML templates and static files, embedded in the
// binary. There is no JavaScript build: htmx is vendored as one file.
package web

import "embed"

// Templates holds the html/template files.
//
//go:embed templates/*.html
var Templates embed.FS

// Static holds CSS, JavaScript and icons, served under /static/.
//
//go:embed static
var Static embed.FS
