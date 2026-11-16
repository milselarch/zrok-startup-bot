package formatting

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// UpperSnakeToCamel converts UPPER_SNAKE_CASE to lowerCamelCase.
// Example: "HELLO_WORLD_FOO" -> "helloWorldFoo"
func UpperSnakeToCamel(s string) string {
	var b strings.Builder
	first := true

	for _, part := range strings.Split(strings.ToLower(s), "_") {
		if part == "" {
			continue // skip leading, trailing, or double underscores
		}
		if first {
			b.WriteString(part)
			first = false
			continue
		}
		r, size := utf8.DecodeRuneInString(part)
		b.WriteRune(unicode.ToUpper(r))
		b.WriteString(part[size:])
	}

	return b.String()
}
