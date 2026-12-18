package tsnode

import "bytes"

// jsComment is the text of one JavaScript or TypeScript comment without its
// delimiters, with the offset of that text in the source.
type jsComment struct {
	offset int
	text   []byte
}

// jsComments returns the comments of a JavaScript or TypeScript source in
// order, stepping over string, template and regular expression literals so
// that comment-like text inside them is not taken for a comment. A `/` starts
// a regular expression where an expression may begin, the usual tokenizer
// heuristic; an unterminated string or regular expression ends at its line.
func jsComments(src []byte) []jsComment {
	l := jsLexer{src: src, regexAllowed: true}
	l.run()
	return l.comments
}

type jsLexer struct {
	src          []byte
	i            int
	regexAllowed bool
	// templateBraces holds, per open `${` of a template literal, how many
	// `{` inside it are still open, so the `}` that resumes the template is known.
	templateBraces []int
	comments       []jsComment
}

var regexAfterKeyword = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true,
	"new": true, "delete": true, "void": true, "throw": true, "case": true,
	"do": true, "else": true, "yield": true, "await": true,
}

func (l *jsLexer) run() {
	for l.i < len(l.src) {
		c := l.src[l.i]
		switch {
		case c == '/' && l.peek(1) == '/':
			l.lineComment()
		case c == '/' && l.peek(1) == '*':
			l.blockComment()
		case c == '/' && l.regexAllowed:
			l.regex()
			l.regexAllowed = false
		case c == '\'' || c == '"':
			l.str(c)
			l.regexAllowed = false
		case c == '`':
			l.i++
			l.template()
		case c == '{':
			if n := len(l.templateBraces); n > 0 {
				l.templateBraces[n-1]++
			}
			l.i++
			l.regexAllowed = true
		case c == '}':
			l.closeBrace()
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			l.i++
		case isIdentifierByte(c):
			start := l.i
			for l.i < len(l.src) && isIdentifierByte(l.src[l.i]) {
				l.i++
			}
			l.regexAllowed = regexAfterKeyword[string(l.src[start:l.i])]
		case c == ')' || c == ']':
			l.i++
			l.regexAllowed = false
		default:
			l.i++
			l.regexAllowed = true
		}
	}
}

func (l *jsLexer) peek(ahead int) byte {
	if l.i+ahead < len(l.src) {
		return l.src[l.i+ahead]
	}
	return 0
}

func isIdentifierByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

func (l *jsLexer) lineComment() {
	start := l.i + 2
	end := len(l.src)
	if n := bytes.IndexByte(l.src[start:], '\n'); n >= 0 {
		end = start + n
	}
	l.comments = append(l.comments, jsComment{offset: start, text: l.src[start:end]})
	l.i = end
}

func (l *jsLexer) blockComment() {
	start := l.i + 2
	end, next := len(l.src), len(l.src)
	if n := bytes.Index(l.src[start:], []byte("*/")); n >= 0 {
		end, next = start+n, start+n+2
	}
	l.comments = append(l.comments, jsComment{offset: start, text: l.src[start:end]})
	l.i = next
}

func (l *jsLexer) str(quote byte) {
	for l.i++; l.i < len(l.src); l.i++ {
		switch l.src[l.i] {
		case '\\':
			l.i++
		case quote:
			l.i++
			return
		case '\n':
			return
		}
	}
}

func (l *jsLexer) regex() {
	inClass := false
	for l.i++; l.i < len(l.src); l.i++ {
		switch c := l.src[l.i]; {
		case c == '\\':
			l.i++
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			l.i++
			return
		case c == '\n':
			return
		}
	}
}

// template scans template literal text up to its closing backtick or the
// next `${`, which opens an expression the main loop lexes.
func (l *jsLexer) template() {
	for ; l.i < len(l.src); l.i++ {
		switch {
		case l.src[l.i] == '\\':
			l.i++
		case l.src[l.i] == '`':
			l.i++
			l.regexAllowed = false
			return
		case l.src[l.i] == '$' && l.peek(1) == '{':
			l.i += 2
			l.templateBraces = append(l.templateBraces, 0)
			l.regexAllowed = true
			return
		}
	}
}

func (l *jsLexer) closeBrace() {
	l.i++
	l.regexAllowed = true
	n := len(l.templateBraces)
	switch {
	case n == 0:
	case l.templateBraces[n-1] == 0:
		l.templateBraces = l.templateBraces[:n-1]
		l.template()
	default:
		l.templateBraces[n-1]--
	}
}
