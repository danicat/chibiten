// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmml

import (
	"fmt"
	"unicode"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokNumber
	tokString
	tokLBrace   // {
	tokRBrace   // }
	tokLBracket // [
	tokRBracket // ]
	tokLParen   // (
	tokRParen   // )
	tokPipe     // |
	tokColon    // :
	tokComma    // ,
	tokEq       // =
	tokStar     // *
	tokTilde    // ~
	tokAt       // @
	tokArrow    // ->
	tokSlash    // /
	tokPlus     // +
	tokMinus    // -
	tokDot      // .
	tokNewline
)

type token struct {
	kind tokenKind
	lit  string
	pos  Pos
}

type lexer struct {
	file string
	src  string
	i    int
	line int
	col  int
}

func tokenize(file, src string) ([]token, error) {
	l := &lexer{file: file, src: src, line: 1, col: 1}
	var out []token
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		out = append(out, tok)
		if tok.kind == tokEOF {
			return out, nil
		}
	}
}

func (l *lexer) peek() byte {
	if l.i >= len(l.src) {
		return 0
	}
	return l.src[l.i]
}

func (l *lexer) peekAt(off int) byte {
	if l.i+off >= len(l.src) {
		return 0
	}
	return l.src[l.i+off]
}

func (l *lexer) advance() byte {
	if l.i >= len(l.src) {
		return 0
	}
	b := l.src[l.i]
	l.i++
	if b == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return b
}

func (l *lexer) skipSpacesAndComments() {
	for l.i < len(l.src) {
		b := l.peek()
		if b == ' ' || b == '\t' || b == '\r' {
			l.advance()
			continue
		}
		if b == '/' && l.peekAt(1) == '/' {
			for l.i < len(l.src) && l.peek() != '\n' {
				l.advance()
			}
			continue
		}
		// `#` starts a comment ONLY at line start or after whitespace (not inside pitch like C#4).
		if b == '#' {
			if l.i == 0 || l.src[l.i-1] == '\n' || l.src[l.i-1] == ' ' || l.src[l.i-1] == '\t' || l.src[l.i-1] == '\r' {
				for l.i < len(l.src) && l.peek() != '\n' {
					l.advance()
				}
				continue
			}
		}
		break
	}
}

func (l *lexer) next() (token, error) {
	l.skipSpacesAndComments()
	pos := Pos{File: l.file, Line: l.line, Col: l.col}
	if l.i >= len(l.src) {
		return token{kind: tokEOF, pos: pos}, nil
	}

	b := l.peek()
	switch b {
	case '\n':
		l.advance()
		return token{kind: tokNewline, lit: "\n", pos: pos}, nil
	case '{':
		l.advance()
		return token{kind: tokLBrace, lit: "{", pos: pos}, nil
	case '}':
		l.advance()
		return token{kind: tokRBrace, lit: "}", pos: pos}, nil
	case '[':
		l.advance()
		return token{kind: tokLBracket, lit: "[", pos: pos}, nil
	case ']':
		l.advance()
		return token{kind: tokRBracket, lit: "]", pos: pos}, nil
	case '(':
		l.advance()
		return token{kind: tokLParen, lit: "(", pos: pos}, nil
	case ')':
		l.advance()
		return token{kind: tokRParen, lit: ")", pos: pos}, nil
	case '|':
		l.advance()
		return token{kind: tokPipe, lit: "|", pos: pos}, nil
	case ':':
		l.advance()
		return token{kind: tokColon, lit: ":", pos: pos}, nil
	case ',':
		l.advance()
		return token{kind: tokComma, lit: ",", pos: pos}, nil
	case '=':
		l.advance()
		return token{kind: tokEq, lit: "=", pos: pos}, nil
	case '*':
		l.advance()
		return token{kind: tokStar, lit: "*", pos: pos}, nil
	case '~':
		l.advance()
		return token{kind: tokTilde, lit: "~", pos: pos}, nil
	case '@':
		l.advance()
		return token{kind: tokAt, lit: "@", pos: pos}, nil
	case '/':
		l.advance()
		return token{kind: tokSlash, lit: "/", pos: pos}, nil
	case '+':
		l.advance()
		return token{kind: tokPlus, lit: "+", pos: pos}, nil
	case '.':
		l.advance()
		return token{kind: tokDot, lit: ".", pos: pos}, nil
	case '-':
		if l.peekAt(1) == '>' {
			l.advance()
			l.advance()
			return token{kind: tokArrow, lit: "->", pos: pos}, nil
		}
		l.advance()
		return token{kind: tokMinus, lit: "-", pos: pos}, nil
	case '"':
		return l.readString(pos)
	}

	if isDigit(b) {
		return l.readNumberOrUnit(pos), nil
	}
	if isIdentStart(b) {
		return l.readIdent(pos), nil
	}
	return token{}, fmt.Errorf("%s: unexpected character %q", pos, b)
}

func (l *lexer) readString(pos Pos) (token, error) {
	l.advance() // opening "
	start := l.i
	for l.i < len(l.src) {
		b := l.peek()
		if b == '"' {
			lit := l.src[start:l.i]
			l.advance()
			return token{kind: tokString, lit: lit, pos: pos}, nil
		}
		if b == '\n' {
			return token{}, fmt.Errorf("%s: unterminated string literal", pos)
		}
		l.advance()
	}
	return token{}, fmt.Errorf("%s: unterminated string literal", pos)
}

func (l *lexer) readNumberOrUnit(pos Pos) token {
	start := l.i
	for l.i < len(l.src) && isDigit(l.peek()) {
		l.advance()
	}
	// Fractional decimal like 5.5 or 0.4 or dotted duration like 4.
	if l.peek() == '.' && (isDigit(l.peekAt(1)) || l.peekAt(1) == ' ' || l.peekAt(1) == '\t' ||
		l.peekAt(1) == '\n' || l.peekAt(1) == '|' || l.peekAt(1) == ')' || l.peekAt(1) == '~' ||
		l.peekAt(1) == '*' || l.peekAt(1) == '@' || l.peekAt(1) == 0) {
		l.advance()
		for l.i < len(l.src) && isDigit(l.peek()) {
			l.advance()
		}
	}
	// Optional unit suffix attached directly to number: Hz, hz, ms, s, t.
	if isLetter(l.peek()) {
		for l.i < len(l.src) && isLetter(l.peek()) {
			l.advance()
		}
	}
	return token{kind: tokNumber, lit: l.src[start:l.i], pos: pos}
}

func (l *lexer) readIdent(pos Pos) token {
	start := l.i
	for l.i < len(l.src) {
		b := l.peek()
		// Allow letters, digits, _, #, and dot inside dotted identifiers like op1.tl or psg.vol.
		if isIdentCont(b) || b == '#' || (b == '.' && isIdentStart(l.peekAt(1))) {
			l.advance()
			continue
		}
		break
	}
	return token{kind: tokIdent, lit: l.src[start:l.i], pos: pos}
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentStart(b byte) bool {
	return isLetter(b) || b == '_' || unicode.IsLetter(rune(b))
}

func isIdentCont(b byte) bool {
	return isLetter(b) || isDigit(b) || b == '_'
}
