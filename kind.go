// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonfilter

import (
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// Kind identifies an operator.
type Kind int

// The operators. The zero value means "no operator".
const (
	And Kind = iota + 1
	Or
	Eq
	Ne
	Rx
	Lt
	Le
	Gt
	Ge
	In
	Nin
	Ct
	Nct
)

var kindInfo = map[Kind]struct{ name, value string }{
	And: {"and", "and"},
	Or:  {"or", "or"},
	Eq:  {"eq", "equal"},
	Ne:  {"ne", "not equal"},
	Rx:  {"rx", "regex"},
	Lt:  {"lt", "less than"},
	Le:  {"le", "less or equal"},
	Gt:  {"gt", "greater than"},
	Ge:  {"ge", "greater or equal"},
	In:  {"in", "in"},
	Nin: {"nin", "nin"},
	Ct:  {"ct", "contains"},
	Nct: {"nct", "not contains"},
}

// String returns the operator name used in filter documents ("eq", "and", ...).
func (k Kind) String() string { return kindInfo[k].name }

// Description returns the descriptive name used in results ("equal", "and", ...).
func (k Kind) Description() string { return kindInfo[k].value }

// IsLogic reports whether k is "and" or "or".
func (k Kind) IsLogic() bool { return k == And || k == Or }

// IsComparison reports whether k is a comparison operator.
func (k Kind) IsComparison() bool { return k >= Eq && k <= Nct }

var upper = cases.Upper(language.Und)

// ParseKind resolves an operator name like the reference implementation: the name is upper-cased with full Unicode
// case mapping and must then equal an operator name. It returns the upper-cased name as well.
func ParseKind(name string) (Kind, string, bool) {
	u := upper.String(name)
	for k, info := range kindInfo {
		if upper.String(info.name) == u {
			return k, u, true
		}
	}
	return 0, u, false
}
