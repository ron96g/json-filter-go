# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
import json, itertools
patterns = [
 "b", ".*b.*", "^a$", "(?i)abc", "(?i)\u00e4", "(?iu)\u00e4", "a.b", "(?s)a.b", "\\d+", "\\w+", "\\s+", "\\p{L}+", "\\p{Alpha}+",
 "\\p{javaLowerCase}+", "\\p{javaUpperCase}+", "a\\hb", "(a+)b\\1", "a(?=b)b", ".*(?<!x)y", "a*+a", "(?>a+)a", "\\Qa.b\\E", "(?<x>a)\\k<x>",
 "foo|bar", "a{2,3}", "a{2}", "a{2,}", "[a-z&&[^aeiou]]+", "\\u00e4\\x41\\t", "(?x) a b # comment", "[abc]", "[^abc]", "[a-c[x-z]]+",
 "[\\d\\s]+", "[^\\d]", "\\D", "\\W", "\\S", "\\H", "\\v", "\\V", "\\R", "a$", "a\\Z", "a\\z", "\\Aa", "(?m)^b$", "(?m)a$", "(?d).", "(?i)[a-c]+",
 "(?i)[^a]", "(?iu)[\u00e0-\u00e5]", "\\bfoo\\b", ".*\\bfoo\\b.*", "\\Bo", "a|", "|a", "()", "(a)|b", "(?:a|b)+", "a??", "a+?", "a*?b",
 "\\p{Lu}", "\\p{IsLatin}+", "\\p{IsGreek}", "\\p{InGreek}", "\\p{Punct}", "\\p{XDigit}+", "\\p{Space}", "\\p{Cntrl}", "\\p{IsAlphabetic}+",
 "\\p{script=Latin}", "\\p{gc=Nd}", "\\P{L}", "\\pL", "\\PL", "[\\p{L}&&[^a-z]]", "\\x{1F600}", "\\uD83D\\uDE00", ".", "..", "\\0101", "\\cA",
 "\\e", "\\a", "\\f", "a\\.b", "\\$", "\\^", "\\[", "\\]", "]", "}", "a]", "a}", "[]a]", "[a-]", "[-a]", "[a\\-z]", "[\\Q-\\E]",
 "(?i)\u0131", "(?i)i", "(?iu)i", "(?iu)\u017f", "(?i)k", "(?iu)k", "(?U)\\w+", "(?U)\\d", "\\N{LATIN SMALL LETTER A}", "\\X",
 "[", "*a", "(a", "a)", "a{", "a{2,1}", "a{,2}", "{", "+", "?", "(?", "(?z)", "(?<1a>x)", "(?<a>x)(?<a>y)", "\\k<b>", "\\9", "(a)\\2",
 "[z-a]", "\\", "a\\", "\\p{Foo}", "\\p{", "\\x", "\\xZ1", "\\u12", "\\0", "\\08", "\\y", "\\i", "[\\y]", "[a", "[^", "(?<=a+)b", "(?<=ab|c)d",
 "a**", "a{1}{2}", "(?i:a)b", "(?-i)a", "(?i)(?-i)a", "x(?i)y", "(?s:.)", "(?m:^)a", "a(?#comment)", "\\Qab", "[\\Qab\\E]+", "(?x)[a b]",
 "\\h+", "(a|ab)(c|bcd)(d*)", "(a*)*b", "(?=a)", "\\G", "\u00df", "(?i)\u00df", "(?iu)SS", "\U0001F600", "[\U0001F600-\U0001F64F]",
]
inputs = ["", "a", "b", "ab", "abc", "ABC", "aab", "aaa", "aabaa", "aaba", "foo", "bar", "foobar", "a\nb", "a\rb", "a\u0085b", "a\u2028b",
 "a\u2029b", "a\tb", "a b", "a\u00a0b", "a\U0001F600b", "\U0001F600", "0123", "\u0661", "a_1", "\u00e4", "\u00c4", "\u00e4\u00f6", "1", "abc\u00e4",
 "A", "bcd", "bad", "\u00e4A\t", "a.b", "axb", "aa", "a\n", "a\r\n", "a\r", "\n", "b\na", "foo bar", "xfoo", "afoob", "\u00df", "SS", "ss",
 "\u0131", "I", "i", "\u017f", "s", "K", "k", "\u212a", "x", "]", "}", "-", "\\", "\u03b1", "\u0391", "\u001b", "\u0007", "\f", "abcd", "abcbcd",
 "aaaa", "y", "xy", "ay", "d", "cd", "abd", " ", "\u3000", "\u000b", "\r\n", "$", "^", "[", "A", "\u0001"]
cases = []
for p in patterns:
    for i in inputs:
        cases.append([p, i])
json.dump(cases, open("corpus.json", "w"), ensure_ascii=True)
print(len(cases))
