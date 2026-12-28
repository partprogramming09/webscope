package code

import (
	"regexp"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

var (
	// writeName are the methods of Eloquent and the query builder that take columns. A project's own createItem() takes its own fields.
	writeName = regexp.MustCompile(`(?i)^(update(OrCreate|OrInsert|Quietly|ExistingPivot)?|(force)?create(Many|Quietly|OrFirst)?|firstOrCreate|insert(GetId|OrIgnore)?|(force)?fill|upsert)$`)
	// notAModel is a receiver whose create or update takes request fields, not columns: a service, or the class itself. $service alone may be a model.
	notAModel   = regexp.MustCompile(`(\w(Service|Repository)\s*(\(\s*\)\s*)?\)?\s*\??->|\$this\s*->\s*create)\s*\w*\s*$`)
	passThrough = regexp.MustCompile(`(?i)^(array|array_\w+|collect|map|mapWithKeys|)$`) // calls that hand their array on; the empty name is a plain parenthesis
	nameBefore  = regexp.MustCompile(`(\w*)\s*$`)
	varBefore   = regexp.MustCompile(`(\$\w+)\s*(?:\[\s*\]\s*)?$`)
	arrowBefore = regexp.MustCompile(`\bfn\s*\([^()]*\)\s*(?::\s*[\w\\?|]+\s*)?$`)
	methodStart = regexp.MustCompile(`\bfunction\s+&?\w+\s*\(`)
)

// writeFinder classifies the uses of a column, and keeps the code of each file it had to read as a whole.
type writeFinder struct {
	all   fsx.Lines
	texts map[string]*phpText
}

// phpText is a file with its comments and the inside of its strings turned into spaces: what is left of brackets is code.
type phpText struct {
	code   string
	starts []int // offset of each line
}

func newWriteFinder(all fsx.Lines) *writeFinder {
	return &writeFinder{all: all, texts: map[string]*phpText{}}
}

// classify is classify by the neighbours of the line and, for the key of an array that is too long for that, by the call that holds the array.
func (w *writeFinder) classify(file string, n int, col string) string {
	ls := w.all[file]
	if classify(ls, n, col) == "WRITES" {
		return "WRITES"
	}
	at := columnKey(col).FindStringIndex(ls[n-1])
	if at == nil {
		return "READS"
	}
	t := w.texts[file]
	if t == nil {
		t = readPHP(ls)
		w.texts[file] = t
	}
	if pos := t.starts[n-1] + at[0]; t.code[pos] != ' ' && t.written(pos, 3) { // a space there: the key is in a comment
		return "WRITES"
	}
	return "READS"
}

func readPHP(ls []string) *phpText {
	t := &phpText{starts: make([]int, len(ls))}
	n := 0
	for i, l := range ls {
		t.starts[i] = n
		n += len(l) + 1
	}
	text := blankComments(strings.Join(ls, "\n"), true)
	b := []byte(text)
	for i := 0; i < len(b); i++ {
		if b[i] != '\'' && b[i] != '"' {
			continue
		}
		end := skipString(text, i)
		for k := i + 1; k < end; k++ {
			if b[k] != '\n' {
				b[k] = ' '
			}
		}
		i = end
	}
	t.code = string(b)
	return t
}

// written says whether the array that holds pos reaches a write call: as its argument, or through a variable (hops at most) that is one.
// An array that is the value of another key belongs to that column, and one given to any other call is not followed.
func (t *phpText) written(pos, hops int) bool {
	depth, sibling := 0, false // sibling: a comma was passed, so what comes before belongs to another element
	for i := pos - 1; i >= 0; i-- {
		c := t.code[i]
		switch c {
		case ')', ']', '}':
			depth++
			continue
		case '(', '[', '{':
			if depth > 0 {
				depth--
				continue
			}
		}
		if depth > 0 {
			continue
		}
		before := t.code[max(0, i-200):i]
		switch c {
		case '{', ';':
			return false
		case ',':
			sibling = true
		case '[':
			sibling = false
		case '(':
			sibling = false
			if name := nameBefore.FindStringSubmatch(before)[1]; writeName.MatchString(name) {
				return !notAModel.MatchString(before)
			} else if !passThrough.MatchString(name) {
				return false
			}
		case '=':
			if sibling {
				continue
			}
			if i+1 < len(t.code) && t.code[i+1] == '>' {
				if !arrowBefore.MatchString(before) {
					return false
				}
				continue
			}
			v := varBefore.FindStringSubmatch(before)
			return v != nil && hops > 0 && t.variableWritten(v[1], i, hops-1)
		}
	}
	return false
}

// variableWritten follows a variable from its assignment at from to the end of the method, or to where it gets a value without the old one.
func (t *phpText) variableWritten(name string, from, hops int) bool {
	semi := strings.IndexByte(t.code[from:], ';')
	if semi < 0 {
		return false
	}
	base := from + semi
	rest := t.code[base:]
	if m := methodStart.FindStringIndex(rest); m != nil {
		rest = rest[:m[0]]
	}
	use := regexp.MustCompile(regexp.QuoteMeta(name) + `\b`)
	for _, m := range use.FindAllStringIndex(rest, -1) {
		after := strings.TrimLeft(rest[m[1]:], " \t\n")
		switch {
		case strings.HasPrefix(after, "[") || strings.HasPrefix(after, "->") && !strings.HasPrefix(after, "->all()") && !strings.HasPrefix(after, "->toArray()"):
			continue
		case strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "==") && !strings.HasPrefix(after, "=>"):
			value, _, _ := strings.Cut(after, ";")
			if !use.MatchString(value) {
				return false
			}
			continue
		}
		if t.written(base+m[0], hops) {
			return true
		}
	}
	return false
}
