package markdown

import "strings"

func EscapeMonospace(text string) string {
	// inside `code`, only ` and \ need escaping
	escapedText := strings.NewReplacer(`\`, `\\`, "`", "\\`").Replace(text)
	return "`" + escapedText + "`"
}
