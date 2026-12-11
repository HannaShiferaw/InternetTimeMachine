package main

import (
	"fmt"
	"strings"
	"time"
)

// WaybackURL builds the public Wayback Machine link for a snapshot:
// web.archive.org/web/<date>/<url>. It is only a link - this program
// never fetches the archive and never pretends to have the old page.
// Open the link and the archive itself shows you what it saved, or
// tells you it has nothing for that date.
func WaybackURL(rawURL, date string) string {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(date))
	if err != nil {
		return ""
	}
	stamp := d.Format("20060102150405")
	return fmt.Sprintf("https://web.archive.org/web/%s/%s", stamp, strings.TrimSpace(rawURL))
}
