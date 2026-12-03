// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ron96g/json-filter-go/internal/javaregex"
)

// expressionNode mirrors com.jayway.jsonpath.internal.filter.ExpressionNode (a Predicate).
type expressionNode interface {
	apply(ctx *predicateContext) bool
}

type logicalOperator int

const (
	logicalAnd logicalOperator = iota
	logicalNot
	logicalOr
)

// logicalExpressionNode mirrors LogicalExpressionNode.
type logicalExpressionNode struct {
	chain    []expressionNode
	operator logicalOperator
}

func (n *logicalExpressionNode) apply(ctx *predicateContext) bool {
	switch n.operator {
	case logicalOr:
		for _, e := range n.chain {
			if e.apply(ctx) {
				return true
			}
		}
		return false
	case logicalAnd:
		for _, e := range n.chain {
			if !e.apply(ctx) {
				return false
			}
		}
		return true
	}
	return !n.chain[0].apply(ctx)
}

// relationalExpressionNode mirrors RelationalExpressionNode.
type relationalExpressionNode struct {
	left     valueNode
	operator relationalOperator
	right    valueNode
}

func (n *relationalExpressionNode) apply(ctx *predicateContext) bool {
	l, r := n.left, n.right
	if p, ok := l.(*pathNode); ok {
		l = p.evaluate(ctx)
	}
	if p, ok := r.(*pathNode); ok {
		r = p.evaluate(ctx)
	}
	return evaluators[n.operator](l, r, ctx)
}

type relationalOperator string

const (
	opGTE      relationalOperator = ">="
	opLTE      relationalOperator = "<="
	opEQ       relationalOperator = "=="
	opTSEQ     relationalOperator = "==="
	opNE       relationalOperator = "!="
	opTSNE     relationalOperator = "!=="
	opLT       relationalOperator = "<"
	opGT       relationalOperator = ">"
	opREGEX    relationalOperator = "=~"
	opNIN      relationalOperator = "NIN"
	opIN       relationalOperator = "IN"
	opCONTAINS relationalOperator = "CONTAINS"
	opALL      relationalOperator = "ALL"
	opSIZE     relationalOperator = "SIZE"
	opEXISTS   relationalOperator = "EXISTS"
	opTYPE     relationalOperator = "TYPE"
	opMATCHES  relationalOperator = "MATCHES"
	opEMPTY    relationalOperator = "EMPTY"
	opSUBSETOF relationalOperator = "SUBSETOF"
	opANYOF    relationalOperator = "ANYOF"
	opNONEOF   relationalOperator = "NONEOF"
)

var relationalOperators = []relationalOperator{opGTE, opLTE, opEQ, opTSEQ, opNE, opTSNE, opLT, opGT, opREGEX, opNIN,
	opIN, opCONTAINS, opALL, opSIZE, opEXISTS, opTYPE, opMATCHES, opEMPTY, opSUBSETOF, opANYOF, opNONEOF}

// relationalOperatorFromString mirrors RelationalOperator.fromString.
func relationalOperatorFromString(s string) relationalOperator {
	upper := strings.ToUpper(s)
	for _, op := range relationalOperators {
		if string(op) == upper {
			return op
		}
	}
	throw(invalidPath("Filter operator " + s + " is not supported!"))
	return ""
}

// ------------------------------------------------------------------------------------------------ FilterCompiler

type filterCompiler struct {
	filter *charIndex
	st     *compileState
}

// compileFilter mirrors FilterCompiler.compile(String).
func compileFilter(filterString jstr, st *compileState) expressionNode {
	filter := newCharIndex(filterString)
	filter.trim()
	if !filter.currentCharIs('[') || !filter.lastCharIs(']') {
		throw(invalidPath("Filter must start with '[' and end with ']'. " + filterString.String()))
	}
	filter.incrementPosition(1)
	filter.decrementEndPosition(1)
	filter.trim()
	if !filter.currentCharIs('?') {
		throw(invalidPath("Filter must start with '[?' and end with ']'. " + filterString.String()))
	}
	filter.incrementPosition(1)
	filter.trim()
	if !filter.currentCharIs('(') || !filter.lastCharIs(')') {
		throw(invalidPath("Filter must start with '[?(' and end with ')]'. " + filterString.String()))
	}
	return (&filterCompiler{filter: filter, st: st}).compile()
}

func (c *filterCompiler) compile() expressionNode {
	var result expressionNode
	err := try(func() {
		result = c.readLogicalOR()
		c.filter.skipBlanks()
		if c.filter.inBoundsPos() {
			throw(invalidPath(fmt.Sprintf("Expected end of filter expression instead of: %s",
				c.filter.subSequence(c.filter.position, c.filter.length()).String())))
		}
	})
	if err != nil {
		if isInvalidPathErr(err) {
			throw(err)
		}
		pos := c.filter.position
		throw(invalidPath("Failed to parse filter: " + c.filter.String() + ", error on position: " + strconv.Itoa(pos) +
			", char: " + jstr{c.filter.currentChar()}.String()))
	}
	return result
}

func (c *filterCompiler) readValueNode() valueNode {
	switch c.filter.skipBlanks().currentChar() {
	case '$', '@':
		return c.readPath()
	case '!':
		c.filter.incrementPosition(1)
		switch c.filter.skipBlanks().currentChar() {
		case '$', '@':
			return c.readPath()
		default:
			throw(invalidPath("Unexpected character: !"))
		}
	}
	return c.readLiteral()
}

func (c *filterCompiler) readLiteral() valueNode {
	switch c.filter.skipBlanks().currentChar() {
	case '\'':
		return c.readStringLiteral('\'')
	case '"':
		return c.readStringLiteral('"')
	case 't', 'f':
		return c.readBooleanLiteral()
	case '-':
		return c.readNumberLiteral()
	case 'n':
		return c.readNullLiteral()
	case '{', '[':
		return c.readJsonLiteral()
	case '/':
		return c.readPattern()
	}
	return c.readNumberLiteral()
}

func (c *filterCompiler) readLogicalOR() expressionNode {
	ops := []expressionNode{c.readLogicalAND()}
	for {
		savepoint := c.filter.position
		if c.filter.hasSignificantSubSequence("||") {
			ops = append(ops, c.readLogicalAND())
		} else {
			c.filter.setPosition(savepoint)
			break
		}
	}
	if len(ops) == 1 {
		return ops[0]
	}
	return &logicalExpressionNode{chain: ops, operator: logicalOr}
}

func (c *filterCompiler) readLogicalAND() expressionNode {
	ops := []expressionNode{c.readLogicalANDOperand()}
	for {
		savepoint := c.filter.position
		if c.filter.hasSignificantSubSequence("&&") {
			ops = append(ops, c.readLogicalANDOperand())
		} else {
			c.filter.setPosition(savepoint)
			break
		}
	}
	if len(ops) == 1 {
		return ops[0]
	}
	return &logicalExpressionNode{chain: ops, operator: logicalAnd}
}

func (c *filterCompiler) readLogicalANDOperand() expressionNode {
	savepoint := c.filter.skipBlanks().position
	if c.filter.skipBlanks().currentCharIs('!') {
		c.filter.readSignificantChar('!')
		switch c.filter.skipBlanks().currentChar() {
		case '$', '@':
			c.filter.setPosition(savepoint)
		default:
			op := c.readLogicalANDOperand()
			return &logicalExpressionNode{chain: []expressionNode{op, nil}, operator: logicalNot}
		}
	}
	if c.filter.skipBlanks().currentCharIs('(') {
		c.filter.readSignificantChar('(')
		op := c.readLogicalOR()
		c.filter.readSignificantChar(')')
		return op
	}
	return c.readExpression()
}

func (c *filterCompiler) readExpression() expressionNode {
	left := c.readValueNode()
	savepoint := c.filter.position
	var result expressionNode
	err := try(func() {
		operator := c.readRelationalOperator()
		right := c.readValueNode()
		result = &relationalExpressionNode{left: left, operator: operator, right: right}
	})
	if err == nil {
		return result
	}
	if !isInvalidPathErr(err) {
		throw(err)
	}
	c.filter.setPosition(savepoint)

	pn := asPathNode(left)
	left = pn.asExistsCheck(pn.shouldExist)
	var right valueNode = falseNode
	if asPathNode(left).shouldExist {
		right = trueNode
	}
	return &relationalExpressionNode{left: left, operator: opEXISTS, right: right}
}

func (c *filterCompiler) readRelationalOperator() relationalOperator {
	begin := c.filter.skipBlanks().position
	if isRelationalOperatorChar(c.filter.currentChar()) {
		for c.filter.inBoundsPos() && isRelationalOperatorChar(c.filter.currentChar()) {
			c.filter.incrementPosition(1)
		}
	} else {
		for c.filter.inBoundsPos() && c.filter.currentChar() != ' ' {
			c.filter.incrementPosition(1)
		}
	}
	operator := c.filter.subSequence(begin, c.filter.position)
	return relationalOperatorFromString(operator.String())
}

func (c *filterCompiler) readNullLiteral() valueNode {
	if c.filter.currentChar() == 'n' && c.filter.inBounds(c.filter.position+3) {
		nullValue := c.filter.subSequence(c.filter.position, c.filter.position+4)
		if nullValue.String() == "null" {
			c.filter.incrementPosition(len(nullValue))
			return nullNodeV
		}
	}
	throw(invalidPath("Expected <null> value"))
	return nil
}

func (c *filterCompiler) readJsonLiteral() valueNode {
	begin := c.filter.position
	openChar := c.filter.currentChar()
	closeChar := uint16('}')
	if openChar == '[' {
		closeChar = ']'
	}
	closingIndex := c.filter.indexOfMatchingCloseChar(c.filter.position, openChar, closeChar, true, false)
	if closingIndex == -1 {
		throw(invalidPath("String not closed. Expected ' in " + c.filter.String()))
	}
	c.filter.setPosition(closingIndex + 1)
	json := c.filter.subSequence(begin, c.filter.position)
	return &jsonNode{json: json.String()}
}

func isPatternFlag(c uint16) bool {
	return patternFlag(c) != 0
}

func patternFlag(c uint16) javaregex.Flags {
	switch c {
	case 'd':
		return javaregex.UnixLines
	case 'i':
		return javaregex.CaseInsensitive
	case 'x':
		return javaregex.Comments
	case 'm':
		return javaregex.Multiline
	case 's':
		return javaregex.DotAll
	case 'u':
		return javaregex.UnicodeCase
	case 'U':
		return javaregex.UnicodeCharacterClass
	}
	return 0
}

func (c *filterCompiler) endOfFlags(position int) int {
	endIndex := position
	for c.filter.inBounds(endIndex) {
		if isPatternFlag(c.filter.charAt(endIndex)) {
			endIndex++
			continue
		}
		break
	}
	return endIndex
}

func (c *filterCompiler) readPattern() valueNode {
	begin := c.filter.position
	closingIndex := c.filter.nextIndexOfUnescaped('/')
	if closingIndex == -1 {
		throw(invalidPath("Pattern not closed. Expected / in " + c.filter.String()))
	}
	if c.filter.inBounds(closingIndex + 1) {
		endFlagsIndex := c.endOfFlags(closingIndex + 1)
		if endFlagsIndex > closingIndex {
			flags := c.filter.subSequence(closingIndex+1, endFlagsIndex)
			closingIndex += len(flags)
		}
	}
	c.filter.setPosition(closingIndex + 1)
	return newPatternNode(c.filter.subSequence(begin, c.filter.position))
}

func (c *filterCompiler) readStringLiteral(endChar uint16) valueNode {
	begin := c.filter.position
	closingSingleQuoteIndex := c.filter.nextIndexOfUnescaped(endChar)
	if closingSingleQuoteIndex == -1 {
		throw(invalidPath("String literal does not have matching quotes. Expected " + jstr{endChar}.String() + " in " + c.filter.String()))
	}
	c.filter.setPosition(closingSingleQuoteIndex + 1)
	return newStringNode(c.filter.subSequence(begin, c.filter.position), true)
}

func (c *filterCompiler) readNumberLiteral() valueNode {
	begin := c.filter.position
	for c.filter.inBoundsPos() && c.filter.isNumberCharacter(c.filter.position) {
		c.filter.incrementPosition(1)
	}
	numberLiteral := c.filter.subSequence(begin, c.filter.position)
	return newNumberNodeFromString(numberLiteral.String())
}

func (c *filterCompiler) readBooleanLiteral() valueNode {
	begin := c.filter.position
	end := c.filter.position + 4
	if c.filter.currentChar() == 't' {
		end = c.filter.position + 3
	}
	if !c.filter.inBounds(end) {
		throw(invalidPath("Expected boolean literal"))
	}
	boolValue := c.filter.subSequence(begin, end+1).String()
	if boolValue != "true" && boolValue != "false" {
		throw(invalidPath("Expected boolean literal"))
	}
	c.filter.incrementPosition(len(boolValue))
	if boolValue == "true" {
		return trueNode
	}
	return falseNode
}

func (c *filterCompiler) readPath() valueNode {
	previousSignificantChar := c.filter.previousSignificantChar()
	begin := c.filter.position
	c.filter.incrementPosition(1)
	for c.filter.inBoundsPos() {
		if c.filter.currentChar() == '[' {
			closingSquareBracketIndex := c.filter.indexOfMatchingCloseChar(c.filter.position, '[', ']', true, false)
			if closingSquareBracketIndex == -1 {
				throw(invalidPath("Square brackets does not match in filter " + c.filter.String()))
			}
			c.filter.setPosition(closingSquareBracketIndex + 1)
		}
		closingFunctionBracket := c.filter.currentChar() == ')' && c.currentCharIsClosingFunctionBracket(begin)
		closingLogicalBracket := c.filter.currentChar() == ')' && !closingFunctionBracket
		if !c.filter.inBoundsPos() || isRelationalOperatorChar(c.filter.currentChar()) || c.filter.currentChar() == ' ' || closingLogicalBracket {
			break
		}
		c.filter.incrementPosition(1)
	}
	shouldExists := previousSignificantChar != '!'
	path := c.filter.subSequence(begin, c.filter.position)
	return &pathNode{path: compileStatic(append(jstr(nil), path...), c.st), shouldExist: shouldExists}
}

func (c *filterCompiler) currentCharIsClosingFunctionBracket(lowerBound int) bool {
	if c.filter.currentChar() != ')' {
		return false
	}
	idx := c.filter.indexOfPreviousSignificantChar()
	if idx == -1 || c.filter.charAt(idx) != '(' {
		return false
	}
	idx--
	for c.filter.inBounds(idx) && idx > lowerBound {
		if c.filter.charAt(idx) == '.' {
			return true
		}
		idx--
	}
	return false
}

func isRelationalOperatorChar(c uint16) bool {
	return c == '<' || c == '>' || c == '=' || c == '~' || c == '!'
}
