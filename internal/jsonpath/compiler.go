// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"strconv"
)

// compileState is shared by all compilers of one top-level compilation (including nested filter and parameter paths).
type compileState struct {
	// fresh is set when the compiled path holds state that its evaluation mutates (see Path.fresh).
	fresh bool
}

// pathCompiler mirrors com.jayway.jsonpath.internal.path.PathCompiler.
type pathCompiler struct {
	path *charIndex
	st   *compileState
}

func (c *pathCompiler) compile() *Path {
	root := c.readContextToken()
	return newCompiledPath(root, root.pathFragment() == "$")
}

// compileStatic mirrors the static PathCompiler.compile(String path).
func compileStatic(path jstr, st *compileState) (p *Path) {
	err := try(func() {
		ci := newCharIndex(path)
		ci.trim()
		if !(ci.charAt(0) == '$') && !(ci.charAt(0) == '@') {
			ci = newCharIndex(append(toJ("$."), path...))
			ci.trim()
		}
		if ci.lastCharIs('.') {
			fail("Path must not end with a '.' or '..'")
		}
		p = (&pathCompiler{path: ci, st: st}).compile()
	})
	if err != nil {
		if isInvalidPathErr(err) {
			throw(err)
		}
		throw(invalidPath(javaToStringErr(err)))
	}
	return p
}

func fail(msg string) {
	throw(invalidPath(msg))
}

func isWhitespace(c uint16) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func isPathContext(c uint16) bool { return c == '$' || c == '@' }

func (c *pathCompiler) readWhitespace() {
	for c.path.inBoundsPos() {
		if !isWhitespace(c.path.currentChar()) {
			break
		}
		c.path.incrementPosition(1)
	}
}

func (c *pathCompiler) readContextToken() *rootToken {
	c.readWhitespace()
	if !isPathContext(c.path.currentChar()) {
		throw(invalidPath("Path must start with '$' or '@'"))
	}
	pathToken := newRootToken(c.path.currentChar())
	if c.path.currentIsTail() {
		return pathToken
	}
	c.path.incrementPosition(1)
	if c.path.currentChar() != '.' && c.path.currentChar() != '[' {
		fail("Illegal character at position " + strconv.Itoa(c.path.position) + " expected '.' or '['")
	}
	c.readNextToken(pathToken)
	return pathToken
}

func (c *pathCompiler) readNextToken(appender *rootToken) bool {
	switch c.path.currentChar() {
	case '[':
		if !c.readBracketPropertyToken(appender) && !c.readArrayToken(appender) && !c.readWildCardToken(appender) &&
			!c.readFilterToken(appender) && !c.readPlaceholderToken(appender) {
			fail("Could not parse token starting at position " + strconv.Itoa(c.path.position) + ". Expected ?, ', 0-9, * ")
		}
		return true
	case '.':
		if !c.readDotToken(appender) {
			fail("Could not parse token starting at position " + strconv.Itoa(c.path.position))
		}
		return true
	case '*':
		if !c.readWildCardToken(appender) {
			fail("Could not parse token starting at position " + strconv.Itoa(c.path.position))
		}
		return true
	default:
		if !c.readPropertyOrFunctionToken(appender) {
			fail("Could not parse token starting at position " + strconv.Itoa(c.path.position))
		}
		return true
	}
}

func (c *pathCompiler) readDotToken(appender *rootToken) bool {
	if c.path.currentCharIs('.') && c.path.nextCharIs('.') {
		appender.append(&scanToken{tokenBase: newTokenBase()})
		c.st.fresh = true
		c.path.incrementPosition(2)
	} else if !c.path.hasMoreCharacters() {
		throw(invalidPath("Path must not end with a '."))
	} else {
		c.path.incrementPosition(1)
	}
	if c.path.currentCharIs('.') {
		throw(invalidPath("Character '.' on position " + strconv.Itoa(c.path.position) + " is not valid."))
	}
	return c.readNextToken(appender)
}

func (c *pathCompiler) readPropertyOrFunctionToken(appender *rootToken) bool {
	if c.path.currentCharIs('[') || c.path.currentCharIs('*') || c.path.currentCharIs('.') || c.path.currentCharIs(' ') {
		return false
	}
	startPosition := c.path.position
	readPosition := startPosition
	endPosition := 0
	isFunction := false
	for c.path.inBounds(readPosition) {
		ch := c.path.charAt(readPosition)
		if ch == ' ' {
			throw(invalidPath("Use bracket notion ['my prop'] if your property contains blank characters. position: " + strconv.Itoa(c.path.position)))
		} else if ch == '.' || ch == '[' {
			endPosition = readPosition
			break
		} else if ch == '(' {
			isFunction = true
			endPosition = readPosition
			break
		}
		readPosition++
	}
	if endPosition == 0 {
		endPosition = c.path.length()
	}

	var functionParameters []*parameter
	if isFunction {
		parenthesisCount := 1
		for i := readPosition + 1; i < c.path.length(); i++ {
			if c.path.charAt(i) == ')' {
				parenthesisCount--
			} else if c.path.charAt(i) == '(' {
				parenthesisCount++
			}
			if parenthesisCount == 0 {
				break
			}
		}
		if parenthesisCount != 0 {
			functionName := c.path.subSequence(startPosition, endPosition).String()
			throw(invalidPath("Arguments to function: '" + functionName + "' are not closed properly."))
		}
		if c.path.inBounds(readPosition + 1) {
			ch := c.path.charAt(readPosition + 1)
			if ch != ')' {
				c.path.setPosition(endPosition + 1)
				functionName := c.path.subSequence(startPosition, endPosition).String()
				functionParameters = c.parseFunctionParameters(functionName)
			} else {
				c.path.setPosition(readPosition + 1)
			}
		} else {
			c.path.setPosition(readPosition)
		}
	} else {
		c.path.setPosition(endPosition)
	}

	property := c.path.subSequence(startPosition, endPosition).String()
	if isFunction {
		if len(functionParameters) > 0 {
			c.st.fresh = true
		}
		appender.append(newFunctionToken(property, functionParameters))
	} else {
		appender.append(newPropertyToken([]string{property}, '\''))
	}
	return c.path.currentIsTail() || c.readNextToken(appender)
}

type paramType int

const (
	paramNone paramType = iota
	paramJSON
	paramPath
)

func (c *pathCompiler) parseFunctionParameters(funcName string) []*parameter {
	typ := paramNone
	groupParen, groupBracket, groupBrace, groupQuote := 1, 0, 0, 0
	endOfStream := false
	var priorChar uint16
	parameters := []*parameter{}
	var param jstr
	for c.path.inBoundsPos() && !endOfStream {
		ch := c.path.currentChar()
		c.path.incrementPosition(1)

		if typ == paramNone {
			if isWhitespace(ch) {
				continue
			}
			if ch == '{' || isDigit(ch) || ch == '"' || ch == '-' {
				typ = paramJSON
			} else if isPathContext(ch) {
				typ = paramPath
			}
		}

		switch ch {
		case '"':
			if priorChar != '\\' && groupQuote > 0 {
				groupQuote--
			} else {
				groupQuote++
			}
		case '(':
			groupParen++
		case '{':
			groupBrace++
		case '[':
			groupBracket++
		case '}':
			if groupBrace == 0 {
				throw(invalidPath("Unexpected close brace '}' at character position: " + strconv.Itoa(c.path.position)))
			}
			groupBrace--
		case ']':
			if groupBracket == 0 {
				throw(invalidPath("Unexpected close bracket ']' at character position: " + strconv.Itoa(c.path.position)))
			}
			groupBracket--
		case ')', ',':
			if ch == ')' {
				groupParen--
				if groupParen < 0 || priorChar == '(' {
					param = append(param, ch)
				}
			}
			if groupQuote == 0 && groupBrace == 0 && groupBracket == 0 &&
				((groupParen == 0 && ch == ')') || groupParen == 1) {
				endOfStream = groupParen == 0
				if typ != paramNone {
					var p *parameter
					switch typ {
					case paramJSON:
						p = &parameter{typ: paramJSON, json: param.String()}
					case paramPath:
						compiler := &pathCompiler{path: newCharIndex(append(jstr(nil), param...)), st: c.st}
						p = &parameter{typ: paramPath, path: compiler.compile()}
					}
					parameters = append(parameters, p)
					param = param[:0]
					typ = paramNone
				}
			}
		}

		if typ != paramNone && !(ch == ',' && groupBrace == 0 && groupBracket == 0 && groupParen == 1) {
			param = append(param, ch)
		}
		priorChar = ch
	}
	if groupBrace != 0 || groupParen != 0 || groupBracket != 0 {
		throw(invalidPath("Arguments to function: '" + funcName + "' are not closed properly."))
	}
	return parameters
}

func (c *pathCompiler) readPlaceholderToken(appender *rootToken) bool {
	if !c.path.currentCharIs('[') {
		return false
	}
	questionmarkIndex := c.path.indexOfNextSignificantChar('?')
	if questionmarkIndex == -1 {
		return false
	}
	nextSignificantChar := c.path.nextSignificantCharFrom(questionmarkIndex)
	if nextSignificantChar != ']' && nextSignificantChar != ',' {
		return false
	}
	expressionBeginIndex := c.path.position + 1
	expressionEndIndex := c.path.nextIndexOf(expressionBeginIndex, ']')
	if expressionEndIndex == -1 {
		return false
	}
	expression := c.path.subSequence(expressionBeginIndex, expressionEndIndex)
	tokens := javaSplit(expression, ',')
	// No predicates can be supplied through this API, so the filter stack is always empty.
	if 0 < len(tokens) {
		throw(invalidPath("Not enough predicates supplied for filter [" + expression.String() + "] at position " + strconv.Itoa(c.path.position)))
	}
	appender.append(&predicateToken{tokenBase: newTokenBase()})
	c.path.setPosition(expressionEndIndex + 1)
	return c.path.currentIsTail() || c.readNextToken(appender)
}

func (c *pathCompiler) readFilterToken(appender *rootToken) bool {
	if !c.path.currentCharIs('[') && !c.path.nextSignificantCharIs('?') {
		return false
	}
	openStatementBracketIndex := c.path.position
	questionMarkIndex := c.path.indexOfNextSignificantChar('?')
	if questionMarkIndex == -1 {
		return false
	}
	openBracketIndex := c.path.indexOfNextSignificantCharFrom(questionMarkIndex, '(')
	if openBracketIndex == -1 {
		return false
	}
	closeBracketIndex := c.path.indexOfClosingBracket(openBracketIndex, true, true)
	if closeBracketIndex == -1 {
		return false
	}
	if !c.path.nextSignificantCharIsFrom(closeBracketIndex, ']') {
		return false
	}
	closeStatementBracketIndex := c.path.indexOfNextSignificantCharFrom(closeBracketIndex, ']')
	criteria := c.path.subSequence(openStatementBracketIndex, closeStatementBracketIndex+1)

	predicate := compileFilter(append(jstr(nil), criteria...), c.st)
	appender.append(&predicateToken{tokenBase: newTokenBase(), predicates: []expressionNode{predicate}})
	c.path.setPosition(closeStatementBracketIndex + 1)
	return c.path.currentIsTail() || c.readNextToken(appender)
}

func (c *pathCompiler) readWildCardToken(appender *rootToken) bool {
	inBracket := c.path.currentCharIs('[')
	if inBracket && !c.path.nextSignificantCharIs('*') {
		return false
	}
	if !c.path.currentCharIs('*') && c.path.isOutOfBounds(c.path.position+1) {
		return false
	}
	if inBracket {
		wildCardIndex := c.path.indexOfNextSignificantChar('*')
		if !c.path.nextSignificantCharIsFrom(wildCardIndex, ']') {
			offset := wildCardIndex + 1
			throw(invalidPath("Expected wildcard token to end with ']' on position " + strconv.Itoa(offset)))
		}
		bracketCloseIndex := c.path.indexOfNextSignificantCharFrom(wildCardIndex, ']')
		c.path.setPosition(bracketCloseIndex + 1)
	} else {
		c.path.incrementPosition(1)
	}
	appender.append(newWildcardToken())
	return c.path.currentIsTail() || c.readNextToken(appender)
}

func (c *pathCompiler) readArrayToken(appender *rootToken) bool {
	if !c.path.currentCharIs('[') {
		return false
	}
	nextSignificantChar := c.path.nextSignificantChar()
	if !isDigit(nextSignificantChar) && nextSignificantChar != '-' && nextSignificantChar != ':' {
		return false
	}
	expressionBeginIndex := c.path.position + 1
	expressionEndIndex := c.path.nextIndexOf(expressionBeginIndex, ']')
	if expressionEndIndex == -1 {
		return false
	}
	expression := javaTrim(c.path.subSequence(expressionBeginIndex, expressionEndIndex))
	if expression.String() == "*" {
		return false
	}
	for _, ch := range expression {
		if !isDigit(ch) && ch != ',' && ch != '-' && ch != ':' && ch != ' ' {
			return false
		}
	}
	if jcontains(expression, ':') {
		appender.append(parseArraySliceOperation(expression))
	} else {
		appender.append(parseArrayIndexOperation(expression))
	}
	c.path.setPosition(expressionEndIndex + 1)
	return c.path.currentIsTail() || c.readNextToken(appender)
}

// parseArrayIndexOperation mirrors ArrayIndexOperation.parse.
func parseArrayIndexOperation(operation jstr) *arrayIndexToken {
	for _, ch := range operation {
		if !isDigit(ch) && ch != ',' && ch != ' ' && ch != '-' {
			throw(invalidPath("Failed to parse ArrayIndexOperation: " + operation.String()))
		}
	}
	// COMMA.split(operation, -1) with COMMA = "\\s*,\\s*"
	var tokens []jstr
	start := 0
	for i := 0; i <= len(operation); i++ {
		if i == len(operation) || operation[i] == ',' {
			tok := operation[start:i]
			if start > 0 {
				for len(tok) > 0 && isRegexSpace(tok[0]) {
					tok = tok[1:]
				}
			}
			if i < len(operation) {
				for len(tok) > 0 && isRegexSpace(tok[len(tok)-1]) {
					tok = tok[:len(tok)-1]
				}
			}
			tokens = append(tokens, tok)
			start = i + 1
		}
	}
	indexes := make([]int32, 0, len(tokens))
	for _, tok := range tokens {
		v, ok := parseIntRadix(tok, 10)
		if !ok {
			throw(invalidPath("Failed to parse token in ArrayIndexOperation: " + tok.String()))
		}
		indexes = append(indexes, v)
	}
	return &arrayIndexToken{tokenBase: newTokenBase(), indexes: indexes}
}

func isRegexSpace(c uint16) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == 0x0b || c == '\f' || c == '\r'
}

// parseArraySliceOperation mirrors ArraySliceOperation.parse.
func parseArraySliceOperation(operation jstr) *arraySliceToken {
	for _, ch := range operation {
		if !isDigit(ch) && ch != '-' && ch != ':' {
			throw(invalidPath("Failed to parse SliceOperation: " + operation.String()))
		}
	}
	tokens := javaSplit(operation, ':')
	tryRead := func(idx int) *int32 {
		if len(tokens) > idx {
			if len(tokens[idx]) == 0 {
				return nil
			}
			v := parseInt(tokens[idx])
			return &v
		}
		return nil
	}
	from := tryRead(0)
	to := tryRead(1)
	var op sliceOp
	switch {
	case from != nil && to == nil:
		op = sliceFrom
	case from != nil:
		op = sliceBetween
	case to != nil:
		op = sliceTo
	default:
		throw(invalidPath("Failed to parse SliceOperation: " + operation.String()))
	}
	return &arraySliceToken{tokenBase: newTokenBase(), from: from, to: to, op: op}
}

func (c *pathCompiler) readBracketPropertyToken(appender *rootToken) bool {
	if !c.path.currentCharIs('[') {
		return false
	}
	potentialStringDelimiter := c.path.nextSignificantChar()
	if potentialStringDelimiter != '\'' && potentialStringDelimiter != '"' {
		return false
	}
	var properties []string
	startPosition := c.path.position + 1
	readPosition := startPosition
	endPosition := 0
	inProperty, inEscape, lastSignificantWasComma := false, false, false

	for c.path.inBounds(readPosition) {
		ch := c.path.charAt(readPosition)
		if inEscape {
			inEscape = false
		} else if ch == '\\' {
			inEscape = true
		} else if ch == ']' && !inProperty {
			if lastSignificantWasComma {
				fail("Found empty property at index " + strconv.Itoa(readPosition))
			}
			break
		} else if ch == potentialStringDelimiter {
			if inProperty {
				nextSignificantChar := c.path.nextSignificantCharFrom(readPosition)
				if nextSignificantChar != ']' && nextSignificantChar != ',' {
					fail("Property must be separated by comma or Property must be terminated close square bracket at index " + strconv.Itoa(readPosition))
				}
				endPosition = readPosition
				prop := c.path.subSequence(startPosition, endPosition)
				properties = append(properties, unescape(prop).String())
				inProperty = false
			} else {
				startPosition = readPosition + 1
				inProperty = true
				lastSignificantWasComma = false
			}
		} else if ch == ',' && !inProperty {
			if lastSignificantWasComma {
				fail("Found empty property at index " + strconv.Itoa(readPosition))
			}
			lastSignificantWasComma = true
		}
		readPosition++
	}
	if inProperty {
		fail("Property has not been closed - missing closing " + jstr{potentialStringDelimiter}.String())
	}
	endBracketIndex := c.path.indexOfNextSignificantCharFrom(endPosition, ']')
	if endBracketIndex == -1 {
		fail("Property has not been closed - missing closing ]")
	}
	endBracketIndex++
	c.path.setPosition(endBracketIndex)
	appender.append(newPropertyToken(properties, potentialStringDelimiter))
	return c.path.currentIsTail() || c.readNextToken(appender)
}
