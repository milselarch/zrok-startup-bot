package formatting

import "strings"

func MarkdownEscapeMonospace(text string) string {
	// inside `code`, only ` and \ need escaping
	escapedText := strings.NewReplacer(`\`, `\\`, "`", "\\`").Replace(text)
	return "`" + escapedText + "`"
}
