package naming

import (
	"strings"
	"unicode"
)

// sanitizeReplacer maps every character that is illegal or awkward on
// common filesystems (Windows in particular) to a space.
var sanitizeReplacer = strings.NewReplacer(
	"<", " ", ">", " ", ":", " ", `"`, " ",
	"/", " ", `\`, " ", "|", " ", "?", " ", "*", " ",
)

// Sanitize replaces filesystem-hostile characters, collapses whitespace
// and trims dangling separators, so names stay identical across Windows
// and Linux mounts.
func Sanitize(name string) string {
	s := sanitizeReplacer.Replace(name)
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	s = strings.Join(strings.Fields(b.String()), " ")
	return strings.Trim(s, " .")
}
