// Command actiontrack extracts action items from Markdown meeting notes,
// tracks their status and prepares follow-up email drafts for review.
package main

import (
	"os"

	"actiontrack/internal/app"
	"actiontrack/internal/core/cli"
)

func main() {
	os.Exit(app.Root().Execute(os.Args[1:], cli.Options{}))
}
