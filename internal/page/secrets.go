package page

import "regexp"

const hidden = "<hidden>"

// secretName is a field that holds a credential: its name ends in one of these words, in any case and with _ or - between words.
const secretName = `[\w.$\[\]-]*?(?:token|jwt|password|passwd|pwd|secret|authorization|api[_-]?key|private[_-]?key|secret[_-]?key|access[_-]?key|password[_-]?confirmation)`

var secrets = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`(?i)("` + secretName + `"\s*:\s*)"(?:[^"\\]|\\.)+"?`), `${1}"` + hidden + `"`},
	{regexp.MustCompile(`(?i)(\\"` + secretName + `\\"\s*:\s*)\\"[^"\\]+(?:\\")?`), `${1}\"` + hidden + `\"`}, // JSON kept as text inside JSON
	{regexp.MustCompile(`(?i)((?:^|[?&\s])` + secretName + `(?:\]|%5D)?=)[^&\s"]+`), `${1}` + hidden},
	{regexp.MustCompile(`(?i)\b(Bearer\s+)[\w.~+/=-]{8,}`), `${1}` + hidden},
	{regexp.MustCompile(`\beyJ[\w-]{5,}\.[\w-]+(?:\.[\w-]*)?`), hidden},
}

// hideSecrets blanks the credentials of a captured text for an answer: they would stay in the conversation. An empty one, a null
// or a number is left, since that is what a test looks for. The capture itself keeps the value: check compares it.
func hideSecrets(s string) string {
	for _, x := range secrets {
		s = x.re.ReplaceAllString(s, x.with)
	}
	return s
}
