// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import "fmt"

// charIndex is a port of com.jayway.jsonpath.internal.CharacterIndex. Note that charAt accesses the underlying
// sequence (bounded by its real length, not by endPosition), exactly like the Java class.
type charIndex struct {
	cs          jstr
	position    int
	endPosition int
}

func newCharIndex(cs jstr) *charIndex {
	return &charIndex{cs: cs, endPosition: len(cs) - 1}
}

func (ci *charIndex) length() int                 { return ci.endPosition + 1 }
func (ci *charIndex) charAt(idx int) uint16       { return ci.cs.charAt(idx) }
func (ci *charIndex) currentChar() uint16         { return ci.cs.charAt(ci.position) }
func (ci *charIndex) currentCharIs(c uint16) bool { return ci.cs.charAt(ci.position) == c }
func (ci *charIndex) lastCharIs(c uint16) bool    { return ci.cs.charAt(ci.endPosition) == c }

func (ci *charIndex) nextCharIs(c uint16) bool {
	return ci.inBounds(ci.position+1) && ci.cs.charAt(ci.position+1) == c
}

func (ci *charIndex) incrementPosition(n int) int { ci.position += n; return ci.position }

func (ci *charIndex) decrementEndPosition(n int) int { ci.endPosition -= n; return ci.endPosition }

func (ci *charIndex) setPosition(p int) int { ci.position = p; return p }

func (ci *charIndex) indexOfMatchingCloseChar(startPosition int, openChar, closeChar uint16, skipStrings, skipRegex bool) int {
	if ci.charAt(startPosition) != openChar {
		throw(invalidPath("Expected " + jstr{openChar}.String() + " but found " + jstr{ci.charAt(startPosition)}.String()))
	}
	opened := 1
	readPosition := startPosition + 1
	for ci.inBounds(readPosition) {
		if skipStrings {
			quoteChar := ci.charAt(readPosition)
			if quoteChar == '\'' || quoteChar == '"' {
				readPosition = ci.nextIndexOfUnescapedFrom(readPosition, quoteChar)
				if readPosition == -1 {
					throw(invalidPath("Could not find matching close quote for " + jstr{quoteChar}.String() + " when parsing : " + ci.cs.String()))
				}
				readPosition++
			}
		}
		if skipRegex {
			if ci.charAt(readPosition) == '/' {
				readPosition = ci.nextIndexOfUnescapedFrom(readPosition, '/')
				if readPosition == -1 {
					throw(invalidPath("Could not find matching close for / when parsing regex in : " + ci.cs.String()))
				}
				readPosition++
			}
		}
		if ci.charAt(readPosition) == openChar {
			opened++
		}
		if ci.charAt(readPosition) == closeChar {
			opened--
			if opened == 0 {
				return readPosition
			}
		}
		readPosition++
	}
	return -1
}

func (ci *charIndex) indexOfClosingBracket(startPosition int, skipStrings, skipRegex bool) int {
	return ci.indexOfMatchingCloseChar(startPosition, '(', ')', skipStrings, skipRegex)
}

func (ci *charIndex) indexOfNextSignificantChar(c uint16) int {
	return ci.indexOfNextSignificantCharFrom(ci.position, c)
}

func (ci *charIndex) indexOfNextSignificantCharFrom(startPosition int, c uint16) int {
	readPosition := startPosition + 1
	for !ci.isOutOfBounds(readPosition) && ci.charAt(readPosition) == ' ' {
		readPosition++
	}
	if ci.charAt(readPosition) == c {
		return readPosition
	}
	return -1
}

func (ci *charIndex) nextIndexOf(startPosition int, c uint16) int {
	readPosition := startPosition
	for !ci.isOutOfBounds(readPosition) {
		if ci.charAt(readPosition) == c {
			return readPosition
		}
		readPosition++
	}
	return -1
}

func (ci *charIndex) nextIndexOfUnescaped(c uint16) int {
	return ci.nextIndexOfUnescapedFrom(ci.position, c)
}

func (ci *charIndex) nextIndexOfUnescapedFrom(startPosition int, c uint16) int {
	readPosition := startPosition + 1
	inEscape := false
	for !ci.isOutOfBounds(readPosition) {
		if inEscape {
			inEscape = false
		} else if ci.charAt(readPosition) == '\\' {
			inEscape = true
		} else if ci.charAt(readPosition) == c {
			return readPosition
		}
		readPosition++
	}
	return -1
}

func (ci *charIndex) nextSignificantCharIsFrom(startPosition int, c uint16) bool {
	readPosition := startPosition + 1
	for !ci.isOutOfBounds(readPosition) && ci.charAt(readPosition) == ' ' {
		readPosition++
	}
	return !ci.isOutOfBounds(readPosition) && ci.charAt(readPosition) == c
}

func (ci *charIndex) nextSignificantCharIs(c uint16) bool {
	return ci.nextSignificantCharIsFrom(ci.position, c)
}

func (ci *charIndex) nextSignificantChar() uint16 {
	return ci.nextSignificantCharFrom(ci.position)
}

func (ci *charIndex) nextSignificantCharFrom(startPosition int) uint16 {
	readPosition := startPosition + 1
	for !ci.isOutOfBounds(readPosition) && ci.charAt(readPosition) == ' ' {
		readPosition++
	}
	if !ci.isOutOfBounds(readPosition) {
		return ci.charAt(readPosition)
	}
	return ' '
}

func (ci *charIndex) readSignificantChar(c uint16) {
	if ci.skipBlanks().currentChar() != c {
		throw(invalidPath(fmt.Sprintf("Expected character: %s", jstr{c}.String())))
	}
	ci.incrementPosition(1)
}

func (ci *charIndex) hasSignificantSubSequence(s string) bool {
	js := toJ(s)
	ci.skipBlanks()
	if !ci.inBounds(ci.position + len(js) - 1) {
		return false
	}
	if ci.subSequence(ci.position, ci.position+len(js)).String() != s {
		return false
	}
	ci.incrementPosition(len(js))
	return true
}

func (ci *charIndex) indexOfPreviousSignificantCharFrom(startPosition int) int {
	readPosition := startPosition - 1
	for !ci.isOutOfBounds(readPosition) && ci.charAt(readPosition) == ' ' {
		readPosition--
	}
	if !ci.isOutOfBounds(readPosition) {
		return readPosition
	}
	return -1
}

func (ci *charIndex) indexOfPreviousSignificantChar() int {
	return ci.indexOfPreviousSignificantCharFrom(ci.position)
}

func (ci *charIndex) previousSignificantChar() uint16 {
	idx := ci.indexOfPreviousSignificantCharFrom(ci.position)
	if idx == -1 {
		return ' '
	}
	return ci.charAt(idx)
}

func (ci *charIndex) currentIsTail() bool        { return ci.position >= ci.endPosition }
func (ci *charIndex) hasMoreCharacters() bool    { return ci.inBounds(ci.position + 1) }
func (ci *charIndex) inBounds(idx int) bool      { return idx >= 0 && idx <= ci.endPosition }
func (ci *charIndex) inBoundsPos() bool          { return ci.inBounds(ci.position) }
func (ci *charIndex) isOutOfBounds(idx int) bool { return !ci.inBounds(idx) }

func (ci *charIndex) subSequence(start, end int) jstr { return ci.cs.substring(start, end) }

func (ci *charIndex) String() string { return ci.cs.String() }

func (ci *charIndex) isNumberCharacter(readPosition int) bool {
	c := ci.charAt(readPosition)
	return isDigit(c) || c == '-' || c == '.' || c == 'E' || c == 'e'
}

func (ci *charIndex) skipBlanks() *charIndex {
	for ci.inBoundsPos() && ci.position < ci.endPosition && ci.currentChar() == ' ' {
		ci.incrementPosition(1)
	}
	return ci
}

func (ci *charIndex) skipBlanksAtEnd() *charIndex {
	for ci.inBoundsPos() && ci.position < ci.endPosition && ci.lastCharIs(' ') {
		ci.decrementEndPosition(1)
	}
	return ci
}

func (ci *charIndex) trim() *charIndex {
	ci.skipBlanks()
	ci.skipBlanksAtEnd()
	return ci
}
