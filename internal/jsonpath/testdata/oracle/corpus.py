#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Generates corpus.json: the (document, path) pairs of the differential test of package jsonpath."""
import decimal
import glob
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", "..", "..", ".."))

docs = {}
cases = []


def add(doc, *paths):
    for p in paths:
        cases.append([doc, p])


docs["store"] = """{
 "store": {
  "book": [
   {"category": "reference", "author": "Nigel Rees", "title": "Sayings of the Century", "price": 8.95},
   {"category": "fiction", "author": "Evelyn Waugh", "title": "Sword of Honour", "price": 12.99},
   {"category": "fiction", "author": "Herman Melville", "title": "Moby Dick", "isbn": "0-553-21311-3", "price": 8.99},
   {"category": "fiction", "author": "J. R. R. Tolkien", "title": "The Lord of the Rings", "isbn": "0-395-19395-8", "price": 22.99}
  ],
  "bicycle": {"color": "red", "price": 19.95}
 },
 "expensive": 10
}"""
docs["arr"] = "[1,2,3,4,5]"
docs["empty_arr"] = "[]"
docs["empty_obj"] = "{}"
docs["num"] = "5"
docs["str"] = '"hello"'
docs["null"] = "null"
docs["true"] = "true"
docs["nested"] = """{"a":{"b":{"c":1,"d":[1,2,{"c":2}]},"c":3},"x":[{"c":4},[{"c":5}],null,"c"],"n":null,"s":"str","i":7,"e":[],"o":{}}"""
docs["types"] = """{"items":[
 {"id":1,"v":1},{"id":2,"v":1.0},{"id":3,"v":"1"},{"id":4,"v":true},{"id":5,"v":null},{"id":6,"v":[1,2]},
 {"id":7,"v":{"a":1}},{"id":8,"v":3000000000},{"id":9,"v":12345678901234567890123},{"id":10,"v":-0.0},
 {"id":11,"v":0},{"id":12,"v":"abc"},{"id":13,"v":"ABC"},{"id":14,"v":""},{"id":15,"v":[]},{"id":16,"v":{}},
 {"id":17,"v":1e2},{"id":18,"v":"1.0"},{"id":19,"v":false},{"id":20,"v":["a","b"]},{"id":21,"v":[1,"a",true,null]},
 {"id":22,"v":"a/b"},{"id":23,"v":"line\\nbreak"},{"id":24,"v":2.5},{"id":25,"v":-3},{"id":26,"v":"\\u00e9t\\u00e9"},
 {"id":27},{"id":28,"v":[[1],[2]]},{"id":29,"v":"$.x"},{"id":30,"v":[{"a":1}]}
], "ref": 1, "refs": [1, "abc", true], "lim": 2.5, "name": "abc", "x": 1}"""
docs["numbers"] = """{"i":1,"l":3000000000,"bi":123456789012345678901234567890,"d":1.5,"d2":0.1,"neg":-7,"z":0,"nz":-0.0,
 "big":1e300,"inf":1e400,"arr":[1,2.5,3000000000,-1,"x",null,true],"ints":[3,1,2],"strs":["a","b","c"],"nan":NaN,
 "mixed":[1,[2,3],{"a":4}],"single":[42],"empty":[],"bd":0.30000000000000000000000001}"""
docs["deep"] = """{"a":[{"b":[{"c":1},{"c":2}]},{"b":[{"c":3}]},{"b":{"c":4}}],"c":0,"k":{"c":[5,6],"d":{"c":{"c":7}}}}"""
docs["keys"] = """{"a":1,"b":"two","c":[3],"d":{"e":4},"with space":5,"q'uote":6,"dq\\"uote":7,"dot.ted":8,"*":9,"[":10,"\\u00fc":11,"":12,"-1":13,"0":14}"""
docs["matrix"] = "[[1,2,3],[4,5,6],[7,8,9],[]]"
docs["objarr"] = """[{"a":1,"b":2},{"a":3},{"b":4},5,null,"s",[{"a":6}]]"""

# ------------------------------------------------------------------ invalid / compile edge cases
invalid = [
    "", " ", "  ", "$", "@", "$.", "$..", "$...", "$.a.", "$.a..", "a", "a.b", "a..b", ".a", "..a", "$a", "$$",
    "$.a b", "$['a b']", "$[", "$]", "$[]", "$[ ]", "$['a", "$['a'", "$['a',]", "$[,'a']", "$['a',,'b']", "$['a' 'b']",
    "$['a'b]", "$[\"a\"]", "$[\"a\",'b']", "$['a',\"b\"]", "$['\\u0041']", "$['\\uzzzz']", "$['\\u00']", "$['a\\'b']",
    "$['a\\\\']", "$['a\\\"b']", "$[x]", "$[1", "$[1]]", "$[1,]", "$[,1]", "$[1,,2]", "$[1 2]", "$[--1]", "$[1-]",
    "$[-]", "$[:]", "$[::]", "$[1:2:3]", "$[1:-]", "$[a:b]", "$[1 :2]", "$[ 1:2 ]", "$[99999999999]", "$[2147483647]",
    "$[-2147483648]", "$[2147483648]", "$[*", "$[* ]", "$[ * ]", "$[*,1]", "$[**]", "$.*", "$*", "$.**", "$..*", "$..**",
    "$[?]", "$[?,?]", "$[ ? ]", "$[?(@.a)]", "$[?(@.a)", "$[?(@.a]", "$[?@.a]", "$[?(@.a)]]", "$[?( @.a )]",
    "$[ ?(@.a) ]", "$[?(@.a == 1)]x", "$.a[0]x", "$.a[0]xy", "$.a[*]x", "$.a['b']x", "$.a['b']xy", "$.a()", "$.a(",
    "$.a(()", "$.a())", "$.sum(1", "$.sum(1,2", "$.sum({)", "$.sum(})", "$.sum(])", "$.sum([)", "$.f(\"a)", "$.length()",
    "$.length( )", "$..length()", "$..a.length()", "$..a[*].length()", "@.a", "@", "@..a", "$ .a", "$. a", "$.a .b",
    "$.a\t", "\t$.a", "$.a\n", "$\n.a", " $.a", "$.a ", "  $.a  ", "$.a  ", "$['a']['b']", "$['a'] ['b']", "$['a'].b",
    "$.a['b'].c[0][1:2][*]..d", "$.['a']", "$..['a']", "$..[0]", "$..[*]", "$..[1:2]", "$..[?(@.a)]", "$.a.[0]",
    "$.a..[0]", "$[0][1][2]", "$[-1]", "$[0,1,2]", "$[0, 1 ,2]", "$[ 0 ]", "$[0 ]", "$[:2]", "$[-2:]", "$[1:3]",
    "$[3:1]", "$[0:0]", "$[1:]", "$[:-1]", "$[-3:-1]", "$['a','b']", "$['a', 'b']", "$[ 'a' , 'b' ]", "$['a','b'].c",
    "$.\u0151", "$['\u0151'][0]x", "$.\u0151[", "$[?(@ ==\u0151", "$[?", "$.\u0151[?", "$[?(", "$.x[?(", "$[?(@.x == 1-2)]",
    "$[?(@.x == 1-2\u0151)]", "$[?(@.x == 1", "$[?(@.x == '1)]", "$[?(@.x == \"1)]", "$[?(@.x == /a)]", "$[?(@.x =~ /a/)]",
    "$[?(@.x =~ /a/i)]", "$[?(@.x =~ /a/q)]", "$[?(@.x =~ /(/)]", "$[?(@.x =~ /[/)]", "$[?(@.x =~ /a/imsxdUu)]",
    "$[?(@.x == tru)]", "$[?(@.x == true)]", "$[?(@.x == trueish)]", "$[?(@.x == nul)]", "$[?(@.x == null)]",
    "$[?(@.x == nullx)]", "$[?(@.x == fals)]", "$[?(@.x ===1)]", "$[?(@.x <> 1)]", "$[?(@.x !! 1)]", "$[?(@.x ~= 1)]",
    "$[?(@.x foo 1)]", "$[?(@.x IN [1])]", "$[?(@.x In [1])]", "$[?(@.x in [1)]", "$[?(@.x in {1)]", "$[?(@.x == {\"a\":1})]",
    "$[?(@.x == [1,2])]", "$[?(@.x == [1,'a'])]", "$[?(@.x == ['a]'])]", "$[?(@.x == 1 && )]", "$[?(@.x == 1 || )]",
    "$[?(@.x == 1 &&& @.y)]", "$[?(@.x == 1 & @.y)]", "$[?(@.x == 1 | @.y)]", "$[?(@.x == 1 and @.y)]", "$[?(!@.x)]",
    "$[?(! @.x)]", "$[?(!(@.x))]", "$[?(!!@.x)]", "$[?(!1)]", "$[?(1)]", "$[?('a')]", "$[?(1 == 1)]", "$[?('a' == 'a')]",
    "$[?(@.x == @.y)]", "$[?($.x == @.y)]", "$[?(@.x == $)]", "$[?(@)]", "$[?($)]", "$[?(@.x)] ", "$[?(@.x ) ]",
    "$[?((@.x))]", "$[?((@.x)]", "$[?(@.x))]", "$[?(@.x == 1))]", "$[?(@.x == '\\uzzzz')]", "$[?(@.x == 1e)]",
    "$[?(@.x == 1.2.3)]", "$[?(@.x == .5)]", "$[?(@.x == -)]", "$[?(@.x == 5.)]", "$[?(@.x == 1E3)]", "$[?(@.x == 0x10)]",
    "$[?(@.x == +1)]", "$[?(@.x == )]", "$[?(@.x ==)]", "$[?(@.x == 1 )]", "$[?(@['x'] == 1)]", "$[?(@[0] == 1)]",
    "$[?(@.x[?(@.y)] )]", "$[?(@.x.length() == 1)]", "$[?(@.x.length( ) == 1)]", "$[?(@.length() == 1)]",
    "$[?(@.x.sum(1,2) > 1)]", "$[?(@.x == $.sum(1,2))]", "$[?(@..x)]", "$[?(@.*)]", "$[?(@.x[*])]", "$[?(@.x size 1)]",
    "$[?(@.x empty true)]", "$[?(@.x exists true)]", "$[?(@.x type 1)]", "$[?(@.x matches 1)]", "$[?(@.x all [1])]",
    "$[?(@.x subsetof [1])]", "$[?(@.x anyof [1])]", "$[?(@.x noneof [1])]", "$[?(@.x contains 1)]", "$[?(@.x nin [1])]",
    "$[?(@.x !== 1)]", "$[?(@.x === 1)]", "$[?(@.x=='a'&&@.y=='b')]", "$[?(@.x=='a'||@.y=='b')]", "$[?(@.x==1)]",
    "$[?(@.x>=1)]", "$[?(@.x<=1)]", "$[?(@.x!=1)]", "$[?(@.x<1)]", "$[?(@.x>1)]", "$[?(@.x=~/a/)]",
    "$[?(@.x == 'a' && (@.y == 1 || @.z == 2))]", "$[?(@.x == 'a' && !(@.y == 1 || @.z == 2))]", "$[?(@.a == ')')]",
    "$[?(@.a == ']')]", "$[?(@.a == '(')]", "$[?(@.a == \"'\")]", "$[?(@.a == '\\'')]", "$[?(@.a =~ /\\)/)]",
    "$[?(@.a =~ /]/)]", "$[?(@.a =~ /a\\/b/)]", "$[?(@['a b'] == 1)]", "$[?(@.a b == 1)]", "$[?(@.a == 1)][?(@.b)]",
    "$[?(@.a == 1),?(@.b)]", "$.sum(@.a)", "$.sum($.a, $.b)", "$.sum( $.a )", "$.sum(\"a\")", "$.sum({\"a\":1})",
    "$.sum([1,2])", "$.sum(-1)", "$.sum(1 , 2)", "$.sum($.a[?(@.b > 1)].c)", "$.sum($.a, (1))", "$.f(a)", "$.f(1)(2)",
    "$.a.b().c", "$.a().b()", "$.length().x", "$.keys()[0]", "$.a[0].length()", "$['a'].length()", "$[0].length()",
    "$.a.length()x", "$.a.length())", "$.a.foo()", "$.min()", "$.concat(\"a\",\"b\")", "$.concat(\"a\\\"b\")",
    "$.append(1,\"a\",{\"b\":2},[3])", "$.index(1)", "$.first()", "$.last()", "$.avg()", "$.stddev()", "$.max()",
    "$.size()", "$.keys()", "$.unknown()", "$.unknown(1)",
]
add("store", *invalid)

# ------------------------------------------------------------------ store navigation
store_paths = [
    "$.store", "$.store.book", "$.store.book[0]", "$.store.book[0].author", "$.store.book[*].author", "$..author",
    "$.store.*", "$.store..price", "$..book[2]", "$..book[-1]", "$..book[-2:]", "$..book[0,1]", "$..book[:2]",
    "$..book[1:2]", "$..book[2:]", "$..book[?(@.isbn)]", "$..book[?(@.price<10)]", "$..book[?(@.price <= $['expensive'])]",
    "$..book[?(@.author =~ /.*REES/i)]", "$..*", "$..book.length()", "$.store.book.length()", "$.store.book[*].price.sum()",
    "$.store.book[*].price", "$..price.sum()", "$..price.avg()", "$..price.min()", "$..price.max()", "$..price.stddev()",
    "$.store.book[0]['author','title']", "$.store.book[*]['author','title']", "$.store.book[0]['author','nope']",
    "$.store.book[0]['nope1','nope2']", "$.store.bicycle['color','price']", "$.store['bicycle','book']",
    "$.store['bicycle','book'].color", "$.store['bicycle','book'][0]", "$.store.book[0].nope", "$.store.nope.x",
    "$.store.book[10]", "$.store.book[-10]", "$.store.book[1,10]", "$.store.book[*].isbn", "$.store.book[?(@.isbn)].isbn",
    "$.store.book[?(!@.isbn)].title", "$.store.book[?(@.category == 'fiction' && @.price > 10)].title",
    "$.store.book[?(@.category == 'reference' || @.price > 20)].title", "$.store.book[?(@.price > $.expensive)].title",
    "$.store.book[?(@.price > $.store.bicycle.price)].title", "$.store.book[?(@.title contains 'of')].title",
    "$.store.book[?(@.author in ['Nigel Rees','Herman Melville'])].title",
    "$.store.book[?(@.author nin ['Nigel Rees','Herman Melville'])].title", "$.store.book[?(@.price size 4)]",
    "$.store.book[?(@.title size 9)].title", "$.store.book[?(@.isbn empty false)].title", "$.store.book.keys()",
    "$.store.book[0].keys()", "$.store.keys()", "$..book[0].keys()", "$.store.book[*].keys()", "$.store.bicycle.keys().length()",
    "$.store.book[0].title.length()", "$.store.book[0].length()", "$.expensive.length()", "$..book[?(@.price == 8.95)].title",
    "$..book[?(@.price == 8.950)].title", "$..book[?(@.price == '8.95')].title", "$..book[?('8.95' == @.price)].title",
    "$..book[?(@.price === 8.95)].title", "$..book[?(@.price !== 8.95)].title", "$..book[?(@.price != 8.95)].title",
    "$..[?(@.price)]", "$..[?(@.color)].color", "$..[0]", "$..[0].author", "$..[1].author", "$..[*].author",
    "$..[1:2].author", "$..['author','title']", "$..book[*]..price", "$..*.price", "$.*.*", "$.*[0]", "$.*.book",
    "$['store']['book'][0]['author']", "$[\"store\"][\"book\"][0][\"author\"]", "$.store.book[0][\"author\",'title']",
    "store.book[0].author", "@.store.bicycle", "$..bicycle", "$..bicycle.color", "$..color", "$..book.author",
    "$..book[*].author.length()", "$.store.book[*].author.concat()", "$.store.book[*].author.concat('x')",
    "$.store.book[0].author.concat(\"-\", $.store.bicycle.color)", "$.store.book.concat(\"x\")",
    "$.store.book[*].price.concat(\"x\")", "$.store.book[0].price.concat()", "$.concat($.store.bicycle)",
    "$.concat($.store.book[*].price)", "$.store.book.first()", "$.store.book.last()", "$.store.book.index(1)",
    "$.store.book.index(-1)", "$.store.book.index(-4)", "$.store.book.index(-5)", "$.store.book.index(4)",
    "$.store.book.index(1.9)", "$.store.book.index(\"1\")", "$.store.book.first().author", "$.store.book.last().title",
    "$.store.book[*].price.first()", "$..price.first()", "$..price.last()", "$.store.bicycle.first()",
    "$.store.book.size()", "$.store.size()", "$.size()", "$.length()", "$.store.book[0].author.size()",
    "$.store.book[?(@.price > 10)].price.max()", "$.store.book[?(@.price > 100)].price.max()",
    "$.store.book[?(@.price > 100)].length()", "$.store.book[?(@.price > 100)]", "$.store.book[?(@.price > 100)].title",
    "$.sum($.store.book[*].price)", "$.sum($.store.book[*].price, 10)", "$.sum(10, $.store.book[0].price)",
    "$.max($..price)", "$.min($..price, 1)", "$.avg($..price, $.expensive)", "$.length($.store.book)",
    "$.length($.store.book[*])", "$.length($..book)", "$.length($.store)", "$.length($.nope)", "$.size($.store.book)",
    "$.store.book.length($.store.bicycle)", "$.store.length($.book)", "$.store.length($.store.book)",
    "$.store.book.append(1)", "$.store.book[*].price.append(1)", "$.store.book[*].price.append(1).length()",
    "$.store.book[0].price.append(1)", "$.store.book.append($.expensive, \"x\").length()", "$..book.append(1)",
    "$.keys($.store)", "$.store.book[?(@.price > $.sum(1, 2))].title", "$.store.book[?(@.price > $.store.book[*].price.min())].title",
    "$.store.book[?(@.price < $.store.book[*].price.avg())].title", "$.store.book[?(@.title.length() > 10)].title",
    "$.store.book[?(@.author.length() == 10)].author", "$.store.book[?(@.keys() contains 'isbn')].title",
    "$.store.book[?(@.price.sum() > 10)].title", "$.store.book[?(@.nope.sum() > 10)].title",
    "$.store.book[?(@.price > @.nope)].title", "$.store.book[?(@.category == $.store.book[1].category)].title",
    "$.store.book[?(@.category == $..book[1].category)].title", "$.store.book[?($.expensive == 10)].title",
    "$.store.book[?($.expensive)].title", "$.store.book[?($.nope)].title", "$.store.book[?(@)].title",
    "$.store.book[?(@.*)].title", "$.store.book[?(@..price)].title", "$.store.book[?(@['isbn','title'])].title",
    "$.store.book[?(@.price > 10 && @.price < 20 || @.isbn)].title", "$.store.book[?(@.price > 10 && (@.price < 20 || @.isbn))].title",
    "$.store.book[?(!(@.price > 10))].title", "$.store.book[?(!(@.price > 10) && @.isbn)].title",
    "$.store.book[?(@.price > 10)][?(@.isbn)].title", "$.store.book[?(@.price > 10)]['title','price']",
    "$.store.book[?(@.price > 10)].length()", "$.store[?(@.color)]", "$.store[?(@.color)].color", "$.store.bicycle[?(@.color)]",
    "$.store.bicycle[?(@.color == 'red')].price", "$.store.bicycle.color[?(@ == 'red')]", "$.expensive[?(@ == 10)]",
    "$[?(@.expensive == 10)]", "$[?(@.expensive)].store.bicycle", "$.store.book[0][?(@ == 'fiction')]",
    "$.store.book[*][?(@ == 'fiction')]", "$.store.book[*].category[?(@ == 'fiction')]",
]
add("store", *store_paths)

# ------------------------------------------------------------------ generic navigation on many docs
generic = [
    "$", "@", "$.a", "$['a']", "$[0]", "$[-1]", "$[*]", "$.*", "$..*", "$..a", "$..c", "$..[0]", "$[0:2]", "$[1:]", "$[:-1]",
    "$[-2:]", "$[0,1]", "$[5]", "$[0].a", "$[*].a", "$.length()", "$.size()", "$.keys()", "$.sum()", "$.avg()", "$.min()",
    "$.max()", "$.stddev()", "$.first()", "$.last()", "$.index(1)", "$.concat()", "$.append(9)", "$[?(@ > 2)]",
    "$[?(@.a)]", "$[?(@ == 'c')]", "$['a','b']", "$..length()", "$..a.length()", "$[*].length()", "$.*.length()",
    "$[0][0]", "$[*][*]", "$[*][0]", "$[*][-1]", "$[*][1:]", "$..[1]", "$..[-1]", "$..[*][0]", "$..[0][0]", "$..c.length()",
]
for d in ["arr", "empty_arr", "empty_obj", "num", "str", "null", "true", "nested", "matrix", "objarr", "deep", "keys", "numbers"]:
    add(d, *generic)

nested_paths = [
    "$.a.b.c", "$.a.b.d[2].c", "$.a.b.d[5]", "$.a.b.d[-1].c", "$.a.b.x", "$.a.x.y", "$.n.x", "$.n[0]", "$.s.x", "$.s[0]",
    "$.i.x", "$.i[0]", "$.i[*]", "$.i.*", "$.e[0]", "$.e[*]", "$.o.x", "$.o[*]", "$.x[*].c", "$.x[1][0].c", "$.x[2].c",
    "$.x[3].c", "$.x[*][0].c", "$..c", "$..[?(@.c)]", "$..[?(@.c)].c", "$..[?(@.c == 2)]", "$..c[0]", "$..d[*]", "$..d[*].c",
    "$..d[2]", "$..d[2].c", "$.a..c", "$.x..c", "$..b..c", "$..['c','d']", "$..*.c", "$..[*].c", "$..x[0]", "$.n[*]",
    "$.n..c", "$.s..c", "$.a.b['c','d']", "$.a.b['c','zz']", "$.a['b','c'].c", "$.a['b','c'].d", "$.a['zz','c'].d",
    "$.a['b','c'][0]", "$.x[1][0]['c','z']", "$.a.b.d.length()", "$.a.length()", "$.s.length()", "$.n.length()",
    "$.e.length()", "$.o.length()", "$.i.length()", "$.e.sum()", "$.e.first()", "$.e.last()", "$.e.index(0)",
    "$.e.concat()", "$.a.b.d.sum()", "$.a.b.d.first()", "$.a.b.d.last()", "$.a.b.d.index(2)", "$.a.b.d.index(-3)",
    "$.a.b.d.index(-2)", "$.x.last()", "$.x.first()", "$.x.concat()", "$.x.concat($.s, $.i, $.n, $.a)",
    "$.a.b.c.sum()", "$.a.sum()", "$.a.b.d.append(3)", "$.a.append(1)", "$.a.b.d.min()", "$.a.b.d.max()",
    "$.x[?(@.c)]", "$.x[?(@.c > 4)]", "$.x[?(@[0].c == 5)]", "$.x[?(@ == null)]", "$.x[?(@ == 'c')]", "$.x[?(@ != 'c')]",
    "$.x[?(@.c == null)]", "$.x[?(!@.c)]", "$.x[?(@.length() == 1)]", "$.a.b.d[?(@ > 1)]", "$.a.b.d[?(@.c)]",
    "$.a[?(@.c)]", "$.a[?(@.c == 1)]", "$.a.b[?(@.c == 1)]", "$.a.b[?(@.c == 1)].c", "$.a.b[?(@.c == 2)].c", "$.a.b.c[?(@ == 1)]",
    "$.i[?(@ == 7)]", "$.n[?(@ == 7)]", "$..b[?(@.c == 1)]", "$[?(@.i == 7)].s", "$[?(@.i == 7)]", "$[?(@.s)]",
    "$.a.b.d[0:1].c", "$.a.b.d[1:5]", "$.a.b.d[:5]", "$.a.b.d[-5:]", "$.a.b.d[-5:1]", "$.a.b.d[1:-1]", "$.a.b.d[2:1]",
    "$.a.b.d[0,0,2]", "$.a.b.d[2,0]", "$.a.b.d[-1,-3,-4]", "$.a.b.d[0,5]",
]
add("nested", *nested_paths)

deep_paths = [
    "$..c", "$..b", "$..b[*]", "$..b[0]", "$..b[0].c", "$..b[*].c", "$..b.c", "$..b[?(@.c > 1)]", "$..b[?(@.c > 1)].c",
    "$..[?(@.c > 1)].c", "$..[?(@.c)]", "$..c[0]", "$..c[*]", "$..c.length()", "$..b.length()", "$..[0].c", "$..[1].c",
    "$..[*].c", "$..*.c", "$..[0:1].c", "$..[-1].c", "$..[0,1].c", "$..['c']", "$..['b','c']", "$..d.c", "$..d..c",
    "$.k..c", "$.a..c", "$.a[*]..c", "$..a[0].b[1].c", "$..c.sum()", "$..b[*].c.sum()", "$.sum($..c)", "$.length($..c)",
    "$..[?(@ == 5)]", "$..[?(@ > 4)]", "$..[?(@.c == 7)]", "$..[?(@.c.c == 7)]", "$..[?(@.length() > 2)]", "$..*[0]",
    "$..d", "$..k", "$..k.c", "$..k.c[0]", "$..k..c", "$..a..b..c", "$..a.b.c", "$..a[*].b[*].c", "$..a[*].b.c",
    "$..[?(@.c)][?(@.c)]", "$..*.*", "$..[*][*]", "$..c[?(@ > 5)]", "$..c.first()", "$..c.last()", "$..b.first()",
    "$..c.keys()", "$..k.keys()", "$..k.length()", "$..c.concat()", "$..c.max()",
]
add("deep", *deep_paths)

keys_paths = [
    "$.a", "$['a']", "$[\"a\"]", "$['with space']", "$.with space", "$['q\\'uote']", "$[\"q'uote\"]", "$['dq\"uote']",
    "$[\"dq\\\"uote\"]", "$['dot.ted']", "$.dot.ted", "$['*']", "$.*", "$['[']", "$['\\u00fc']", "$['\u00fc']",
    "$.\u00fc", "$['']", "$[\"\"]", "$['-1']", "$['0']", "$.0", "$.-1", "$[0]", "$['a','b','zz']", "$['a', 'b']",
    "$[ 'a' ]", "$['a']['zz']", "$['zz']", "$['zz']['a']", "$['a','zz'].x", "$.d.e", "$.d['e']", "$.c[0]", "$.b.x",
    "$['a','b']['x']", "$['c','d'][0]", "$['c','d'].e", "$['c','d','zz'].e", "$.keys()", "$.d.keys()", "$.keys().length()",
    "$[?(@ == 1)]", "$['a\\b']", "$['a\\\\b']", "$['\\'']", "$['\\u0061']", "$['\\t']", "$['a',\"b\"]",
    "$[?(@['with space'] == 5)]", "$[?(@.a == 1)]", "$..['with space']", "$..[\"q'uote\"]",
]
add("keys", *keys_paths)

types_filters = []
for op_val in [
    "== 1", "== 1.0", "== 1.00", "== '1'", "== \"1\"", "== '1.0'", "== true", "== false", "== null", "== [1,2]", "== [1, 2]",
    "== [2,1]", "== {\"a\":1}", "== {'a':1}", "== {\"a\":1.0}", "== []", "== {}", "== 'abc'", "== \"abc\"", "== 100",
    "== 3000000000", "== 12345678901234567890123", "== -0.0", "== 0", "== -0", "== 0.0", "== 2.5", "== 25e-1",
    "=== 1", "=== '1'", "=== true", "=== null", "=== [1,2]", "!= 1", "!= '1'", "!== 1", "!== '1'", "!= null",
    "< 1", "<= 1", "> 1", ">= 1", "< 2", "> 0", "< 'b'", "> 'B'", "<= 'abc'", ">= 'abc'", "< true", "> null",
    "< [1,3]", "> 1e1", "< -1", "> -4", "< 1.5", ">= 3e9", "> 12345678901234567890122",
    "=~ /a.c/", "=~ /A.C/", "=~ /a.c/i", "=~ /1/", "=~ /1.0/", "=~ /true/", "=~ /.*/", "=~ /^$/", "=~ /[ab]/",
    "=~ /a\\/b/", "=~ /line.break/", "=~ /line.break/s", "=~ /line$/m", "=~ /LINE.*/si", "=~ /\u00e9t\u00e9/",
    "=~ /\u00c9T\u00c9/iu", "=~ /\u00c9T\u00c9/i", "=~ /\\w+/U", "=~ /a b c/x", "=~ /\\d/", "=~ /1|2/", "=~ /(a)\\1/",
    "in [1,2]", "in [1.0]", "in ['1']", "in [true]", "in [null]", "in ['abc','x']", "in []", "in [[1,2]]", "in [{'a':1}]",
    "in ['$.x']", "in ['@.v']", "in ['[1,2]']", "in [\"'abc'\"]", "in ['\\'abc\\'']", "in ['\"abc\"']", "in 1", "in 'abc'",
    "in {\"a\":1}", "in [1e0]", "in [100]", "in [3000000000]", "in [-0.0]", "in [0]",
    "nin [1,2]", "nin []", "nin 'x'", "nin [null]",
    "contains 1", "contains 'a'", "contains 'b'", "contains 'bc'", "contains null", "contains true", "contains [1]",
    "contains '1'", "contains 2",
    "size 2", "size 0", "size 3", "size 1", "size '2'", "size 2.9", "size -1", "size 4294967298",
    "empty true", "empty false", "empty 1", "empty 'true'",
    "subsetof [1,2,3]", "subsetof [1]", "subsetof []", "subsetof ['a','b','c']", "subsetof 1",
    "anyof [1,5]", "anyof [5]", "anyof ['a']", "anyof []", "anyof 'a'",
    "noneof [1,5]", "noneof [5]", "noneof ['a']", "noneof []",
    "all [1]", "type 1", "matches 1", "exists true", "exists false", "exists 1",
    "== @.id", "== $.ref", "== $.refs[0]", "in $.refs", "== $.name", "> $.lim", "< $.lim", "== $.nope", "!= $.nope",
    "in $.nope", "== $.items[0].v", "== $.items[5].v", "== $.items[6].v", "== $.items[6]", "contains $.ref",
    "subsetof $.refs", "anyof $.refs", "noneof $.refs", "== $.keys()", "== $.items.length()", "== @.v",
]:
    types_filters.append("$.items[?(@.v " + op_val + ")].id")
for op_val in ["== 1", "== 'abc'", "in [1,'abc']", "contains 1", "size 2", "empty true", "=~ /a.*/", "== [1,2]", "> 0",
               "== null", "!= null", "anyof [1]", "subsetof [1,2]"]:
    types_filters.append("$.items[?(" + op_val.replace("== ", "").replace("!= ", "") + " " + op_val.split(" ")[0] + " @.v)].id"
                         if False else "$.items[?(" + " ".join(op_val.split(" ")[1:]) + " " + op_val.split(" ")[0] + " @.v)].id")
types_filters += [
    "$.items[?(@.v)].id", "$.items[?(!@.v)].id", "$.items[?(@.v.a)].id", "$.items[?(@.v[0])].id", "$.items[?(@.v[*])].id",
    "$.items[?(@.v.length() == 2)].id", "$.items[?(@.v.length() > 0)].id", "$.items[?(@.v.size() > 0)].id",
    "$.items[?(@.v.sum() > 1)].id", "$.items[?(@.v.first() == 1)].id", "$.items[?(@.v.keys() contains 'a')].id",
    "$.items[?(@.v.concat() == 'a')].id", "$.items[?(@.v.concat() == 'ab')].id", "$.items[?(@.v.max() >= 1)].id",
    "$.items[?(@.id > 5 && @.id < 10)].v", "$.items[?(@.id < 3 || @.id > 28)].v", "$.items[?(!(@.id < 29))].v",
    "$.items[?(@.id == 1 && @.v == 1 && @.v === 1)].id", "$.items[?(@.v == 1 || @.v == 'abc' || @.v == true)].id",
    "$.items[?(@.v == $.items[0].v)].id", "$.items[?(@.v == $.x)].id", "$.items[?(@.v != $.x)].id",
    "$.items[?(@.v =~ /[a-z]+/ && @.id > 12)].id", "$.items[?(@.v =~ /(/)].id", "$.items[?(/a/ =~ @.v)].id",
    "$.items[?(/abc/ == @.v)].id", "$.items[?(@.v =~ 'abc')].id", "$.items[?(@.v =~ @.v)].id", "$.items[?(/a/ =~ /a/)].id",
    "$.items[?(@.v =~ /1/ || @.v =~ /a/)].id", "$.items[?(@.v[0] == 1)].id", "$.items[?(@.v[1] == 2)].id",
    "$.items[?(@.v['a'] == 1)].id", "$.items[?(@.v.a == 1)].v", "$.items[?(@.v..a == 1)].id", "$.items[?(@..a)].id",
    "$.items[?(@.v[?(@ == 'a')])].id", "$.items[?(@.v[?(@.a == 1)])].id", "$.items[?(@.v[?(@ == 9)])].id",
    "$.items[?(@.id == 29)].v", "$.items[?(@.v == '$.x')].id", "$.items[?(@.v in ['$.x'])].id",
    "$.items[?(@.v in [\"$.x\"])].id", "$.items[?(@.v in ['$.x ', 'abc'])].id", "$.items[?(@.v in [' $.x', 'abc'])].id",
    "$.items[?(@.v in ['$..', 'abc'])].id", "$.items[?(@.v in [' [1] ', 'abc'])].id", "$.items[?(@.v in ['[1', 'abc'])].id",
    "$.items[?(@.v in ['\\\\uzzzz'])].id", "$.items[?(@.v in [[1,2],[3]])].id", "$.items[?(@.v in [{'a':1}])].id",
    "$.items[?(@.v contains [1,2])].id", "$.items[?(@.v == [1,2] )].id", "$.items[?([1,2] == @.v)].id",
    "$.items[?({\"a\":1} == @.v)].id", "$.items[?([1, 2] == [1,2])].id", "$.items[?([1,2] == [1,2])].id",
    "$.items[?(@.v == [1,2)].id", "$.items[?(@.v == {a:1})].id", "$.items[?(@.v == [1,2,)].id", "$.items[?(@.v == [x])].id",
    "$.items[?(@.v in [1,2,)].id", "$.items[?(@.v == [1,2]x)].id", "$.items[?(@.v == {\"a\":1,\"a\":2})].id",
    "$.items[?(@.v == [NaN])].id", "$.items[?(@.v in [NaN, 1])].id", "$.items[?(@.v in [1e400])].id",
    "$.items[?(@.id in [1,2,3])].v", "$.items[?(@.id in [1.0,2.0])].v", "$.items[?(@.id == '1')].v", "$.items[?(@.id == 1.0)].v",
    "$.items[?(@.v === @.v)].id", "$.items[?(@.v == @.v)].id", "$.items[?(@.v != @.v)].id",
    "$.items[?(@.v size @.id)].id", "$.items[?(@.v contains @.id)].id", "$.items[?(@.v in $.refs)].id",
    "$.items[?(@.v nin $.refs)].id", "$.items[?(@.v subsetof $.refs)].id", "$.items[?(@.v anyof $.refs)].id",
    "$.items[?(@.v noneof $.refs)].id", "$.items[?(@.v subsetof @.v)].id", "$.items[?(@.v empty @.v)].id",
    "$.items[?(@.v exists @.v)].id", "$.items[?(@.v.nope)].id", "$.items[?(@.v.nope == 1)].id",
    "$.items[?(@.v.nope != 1)].id", "$.items[?(@.v.nope.x == 1)].id", "$.items[?(@.nope == null)].id",
    "$.items[?(@.v == null || @.v.nope == null)].id", "$.items[?(@.v[5] == 1)].id", "$.items[?(@.v[-1] == 2)].id",
    "$.items[?(@.v.unknown() == 2)].id", "$.items[?(@.v.length() == $.items.length())].id",
    "$.items[?(@.v == $.nope.length())].id", "$.items[?(@.v == $.items[?(@.id == 1)].v)].id",
    "$.items[?(@.v in $.items[?(@.id < 3)].v)].id", "$.items[?(@.v in $.items[*].v)].id",
    "$.items[?(@.id == $.items[29].v[0].a)].id", "$.items[?(@.id == $.items.length())].id",
    "$.items[?(@.id == $.sum($.items[0].id, $.items[1].id))].id", "$.items[?(@.id == $.items[*].id.max())].v",
    "$.items[?(@.id > $.items[*].v.sum())].id", "$.items[?(@.v.avg() > 0)].id", "$.items[?(@.v.stddev() >= 0)].id",
    "$.items[?(@.v.min() < 2)].id", "$.items[?(@.v.last() == 2)].id", "$.items[?(@.v.index(0) == 1)].id",
    "$.items[?(@.v.append(9).length() == 3)].id", "$.items[?(@.v.length($.refs) == 3)].id",
    "$.items[?(@.v.length(1) == 3)].id", "$.items[?(@.v[*].length() == 1)].id",
    "$.items[?(@.v exists true)].id", "$.items[?(@.v empty false)].id", "$.items[?(@.v size 0)].id",
    "$.items[?(@.v > 0 && @.v < 3)].id", "$.items[?(@.v > '0' && @.v < 'b')].id",
    "$.items[?(@.v)][?(@.id > 20)].id", "$.items[?(@.v)]['id']", "$.items[?(@.v)]['id','v']",
    "$.items[?(@.v)].v[0]", "$.items[?(@.v)].v.a", "$.items[?(@.v)].v[*]", "$.items[?(@.v)].v..a",
    "$.items[?(@.v)].length()", "$.items[?(@.v)].v.length()", "$.items[*].v.length()", "$.items[*].v.sum()",
    "$.items[*].v.keys()", "$.items[*].v.first()", "$.items[*].v.concat()", "$.items[*].v[0]", "$.items[*].v[*]",
    "$.items[*].v.a", "$.items[*]['v']", "$.items[*]['v','id']", "$.items[0:3].v", "$.items[-2:].v", "$.items[28].v[*][0]",
    "$.items[*].v.nope", "$.items[29].v[0].a", "$.items[29].v[*].a", "$.items[29].v.a", "$.items[29]..a",
]
add("types", *types_filters)

numbers_paths = [
    "$.i", "$.l", "$.bi", "$.d", "$.d2", "$.neg", "$.z", "$.nz", "$.big", "$.inf", "$.nan", "$.bd", "$.arr", "$.arr.sum()",
    "$.arr.avg()", "$.arr.min()", "$.arr.max()", "$.arr.stddev()", "$.arr.length()", "$.arr.concat()", "$.arr.first()",
    "$.arr.last()", "$.arr.index(2)", "$.arr.index(6)", "$.arr.index(7)", "$.arr.index(-7)", "$.arr.index(-8)",
    "$.ints.sum()", "$.ints.avg()", "$.ints.stddev()", "$.ints.min()", "$.ints.max()", "$.strs.sum()", "$.strs.concat()",
    "$.strs.concat('-', 1, true)", "$.strs.concat($.ints)", "$.strs.concat($.mixed)", "$.strs.concat($.i, $.d, $.bi)",
    "$.single.first()", "$.single.last()", "$.single.index(0)", "$.single.index(-1)", "$.empty.first()", "$.empty.last()",
    "$.empty.sum()", "$.empty.max()", "$.empty.avg()", "$.empty.length()", "$.empty.concat()", "$.mixed.sum()",
    "$.mixed.length()", "$.mixed.concat()", "$.sum($.i, $.l, $.bi, $.d)", "$.sum($.arr)", "$.sum($.ints, $.arr)",
    "$.max($.neg)", "$.max($.neg, -10)", "$.min($.big, $.inf)", "$.sum($.inf)", "$.sum($.nan)", "$.max($.nan)", "$.avg($.nan)",
    "$.sum($.nope)", "$.sum($.arr[*])", "$.sum($.arr[?(@ > 1)])", "$.i.sum()", "$.i.sum(1)", "$.d.sum(1)", "$.sum(1, 2.5)",
    "$.sum(1, \"2\")", "$.sum(-1, -2)", "$.sum({\"a\":1})", "$.sum([1,2,3])", "$.sum([1,[2,3]])", "$.sum(1e400)",
    "$.sum(12345678901234567890)", "$.sum(1.5e3)", "$.sum(NaN)", "$.sum(\"a\")", "$.sum({)", "$.sum(1 2)", "$.sum(01)",
    "$.avg(1, 2, 4)", "$.stddev(1, 2, 3, 4)", "$.stddev(0.1, 0.2, 0.3)", "$.min(3, 1, 2)", "$.max(-1, -2)",
    "$.concat(\"a\", 1, $.i)", "$.concat(\"a\\\"b\")", "$.concat(\"a,b\", \"c\")", "$.concat(\"a)b\")", "$.concat(\"(\")",
    "$.concat({\"x\":\"y\"})", "$.concat([1,2])", "$.ints.append(4)", "$.ints.append(4, 5).sum()", "$.ints.append($.d)",
    "$.ints.append({\"a\":1})", "$.ints.append(\"x\").length()", "$.i.append(1)", "$.ints.index($.i)", "$.ints.index(\"1\")",
    "$.ints.index(1.9)", "$.ints.index(3000000000)", "$.ints.index($.nz)", "$.ints.index($.bi)",
    "$.arr[?(@ > 1)]", "$.arr[?(@ >= 2.5)]", "$.arr[?(@ == 2.50)]", "$.arr[?(@ == 3000000000)]", "$.arr[?(@ == 3e9)]",
    "$.arr[?(@ < 0)]", "$.arr[?(@ == 'x')]", "$.arr[?(@ > 'a')]", "$.arr[?(@ == null)]", "$.arr[?(@ == true)]",
    "$.arr[?(@ in [1, 'x'])]", "$[?(@.nz == 0)]", "$[?(@.nz == -0.0)]", "$[?(@.nz === 0)]", "$[?(@.bi > 1e29)]",
    "$[?(@.bi == 123456789012345678901234567890)]", "$[?(@.big > 1e299)]", "$[?(@.inf > 1)]", "$[?(@.nan > 1)]",
    "$[?(@.nan == 1)]", "$[?(@.d2 == 0.1)]", "$[?(@.d2 == 0.10)]", "$[?(@.d2 == '0.1')]", "$[?(@.bd > 0.3)]",
    "$[?(@.l == 3000000000)]", "$[?(@.l == 3e9)]", "$[?(@.i == 1)].i", "$[?(@.arr[2] == 3e9)].i", "$.arr[?(@ =~ /3.*/)]",
    "$.arr[?(@ =~ /2.5/)]", "$.arr[?(@ =~ /tr.e/)]", "$.arr[?(@ =~ /x|1/)]", "$.mixed[?(@ == [2,3])]", "$.mixed[?(@.a == 4)]",
    "$.mixed[?(@ contains 3)]", "$.mixed[?(@ size 2)]", "$.mixed[?(@ empty false)]", "$.mixed[?(@ in [[2,3]])]",
    "$.mixed[?(@[0] == 2)]", "$.mixed[*][0]", "$.mixed[*].a", "$.mixed..a", "$.mixed[?(@.length() == 2)]",
    "$.nan.length()", "$.ints[?(@ > $.i)]", "$.ints[?(@ > $.d)]", "$.ints[?(@ in $.ints)]", "$.ints[?(@ == $.ints[0])]",
]
add("numbers", *numbers_paths)

matrix_paths = ["$[*][1]", "$[1][*]", "$[1:][0]", "$[*][-1]", "$..[1]", "$[*].length()", "$[*][?(@ > 4)]", "$[?(@[0] > 3)]",
                "$[?(@.length() == 3)][2]", "$[*][0:2]", "$[*].sum()", "$[3][0]", "$[3].first()", "$[3].sum()",
                "$..[?(@ == 5)]", "$[?(@ contains 5)]", "$[?(@ size 3)]", "$[?(@ empty true)]", "$[?(5 in @)]",
                "$[?(@ anyof [5, 9])]", "$[?(@ noneof [5])]", "$[?(@ subsetof [1,2,3,4])]", "$[0,2][1]"]
add("matrix", *matrix_paths)

objarr_paths = ["$[*].a", "$[*]['a','b']", "$[?(@.a)].a", "$[?(@.a > 1)]", "$[?(@ == 5)]", "$[?(@ == 's')]", "$[?(@ == null)]",
                "$[?(@[0].a == 6)]", "$..a", "$..[?(@.a)].a", "$[0:2]['a','b']", "$[3].a", "$[4].a", "$[4][0]", "$[5].a",
                "$[5][0]", "$[6].a", "$[6][0].a", "$[6][*].a", "$[*][0]", "$[*][0].a", "$[*].a.length()", "$[0].a.b",
                "$[1]['a','b']", "$[2]['a','b']", "$[?(@.b)]['a','b']", "$[?(!@.a)]", "$[?(@.a == 1 || @.b == 4)].b"]
add("objarr", *objarr_paths)

# ------------------------------------------------------------------ extra edge cases
docs["scan"] = """{"a":[{"b":1,"c":[{"b":2}]},{"b":3},[{"b":4},{"b":5}]],"b":0,"m":[[{"b":6}],[{"b":7},{"b":8}]],"o":{"x":{"b":9},"y":[{"b":10}]}}"""
add("scan", "$..[0].b", "$..[1].b", "$..[*].b", "$..[0:1].b", "$..[0,1].b", "$..[-1].b", "$..[0]['b','c']", "$..[0][0].b",
    "$..[0].c[0].b", "$..[?(@.b)].b", "$..[?(@.b > 2)].b", "$..*.b", "$..b", "$..[0]", "$..[1]", "$..m[0].b", "$..m[*].b",
    "$..m..b", "$.m..[0].b", "$..o..b", "$..[0].x", "$..x.b", "$..y[0].b", "$..[?(@.length() == 2)]", "$..[?(@[0])]",
    "$..[?(@[0].b)]", "$..[?(@.b)][0]", "$..[0].b.length()", "$..b.length()", "$..b.sum()", "$..[0].b.sum()",
    "$..[*].b.max()", "$..[0]..b", "$..[*]..b", "$..[0].length()", "$..length()", "$..*.length()", "$..[0].keys()",
    "$..['b','c']", "$..['b']", "$..[0]['b']", "$..[1]['b']", "$.a..b", "$.a[*]..b", "$.a[2]..b", "$.a[2][*].b",
    "$.length($..b)", "$.length($..[0])", "$.length($.a)", "$.length($.a[*])", "$.length($.a[*].b)", "$.length($.a[0])",
    "$.length($.m[*][*])", "$.length($['a','b'])", "$.length($.length($.a))", "$.length($.a.length())", "$.length(@.a)",
    "$.size($.o)", "$.length($.o.x)", "$.length($.b)", "$.length($.nope)", "$.length($..nope)", "$.length(5)",
    "$.length(\"x\")", "$.length({\"a\":1})", "$.a.length($.a)", "$.a.length($.m)", "$.a[*].length($.m)",
    "$.sum($.a[*].b)", "$.sum($.a[*].b, $.m[*][*].b)", "$.a[*].sum($.a[*].b)", "$.a[*].sum($.m[*][*].b)",
    "$.a[*].sum($..b)", "$.a[*].c.sum($.a[*].b)", "$.m[*].sum($.a[*].b)", "$.m[*].concat($.a[*].b)",
    "$.a[?(@.b < $.sum($.a[*].b))].b", "$.a[?(@.b < @.c.sum($.a[*].b))].b", "$.a[?(@.c.length($.m) == 2)].b",
    "$.a[?(@.c.length($.m[*]) == 2)].b", "$.a[?(@.b.sum($.m[*][*].b) > 21)].b", "$.a[*].b.sum($.m[*][*].b)",
    "$.m[*][?(@.b.sum($.m[*][*].b) > 27)].b", "$.m[*][?(@.b.sum($.a[*].b, 1) > 6)].b",
    "$.m[*].length($.m[*][*])", "$.m[*].append($.a[*].b)", "$.m[*].append($.b).length()", "$..b.append(1)",
    "$..[0].append(1)", "$.a[*].concat($.a[*].b)", "$.a[*].length($.a[*])", "$.a[*].length($..b)",
    "$.a[*].length($.a[*].c[*])", "$.a[*].length($['a','b'])",
)
docs["ctx"] = """{"l":[1,"a/b",{"k":[null,true,1.5,1e20,-0.0,"\\u2001\\u00e9\\u0000"]}],"m":{"x":{"y":"z/"},"a":[{"b":"c"}],"n":null,"d":2.0E-5},"s":"x\\"y","f":1.0E10}"""
add("ctx", "$.l[0][0]", "$.m[0]", "$.l.x", "$.m.x[0]", "$.l[2][0]", "$.l[2].k[0][0]", "$.l[2].k.x", "$.s[0]", "$.f[0]",
    "$.m.x.y[0]", "$.m.a[0].b[0]", "$.m.n.x", "$.m.n[0]", "$.m.n[?(@)]", "$.m[?(@)]", "$.m.x.y[?(@)]", "$.s[?(@)]",
    "$.f[?(@)]", "$.l[2].k[3][?(@)]", "$.m.d[?(@)]", "$.m.a[?(@)]", "$.m[*].y[0]", "$.m['x','a'][0]", "$.m.x.y.z",
    "$.l[2].k[5].x", "$.l[2].k[4][0]", "$.m.d.x", "$.l.concat()", "$.m.concat($.m)", "$.concat($.l)", "$.concat($.m.a)",
    "$.concat($.l[2].k)", "$.m.keys().concat()", "$.concat($.m.keys())", "$.concat($.l[2])", "$.l[?(@.k[?(@ == true)])]",
    "$.l[?(@ == 'a/b')]", "$.l[?(@ =~ /a.b/)]", "$.l[2].k[?(@ == 1e20)]", "$.l[2].k[?(@ == 100000000000000000000)]",
    "$.l[2].k[?(@ < 0)]", "$.l[2].k[?(@ == 0)]", "$.l[2].k[?(@ === -0.0)]", "$.m[?(@.d == 0.00002)]", "$[?(@.f == 1e10)].s",
    "$.m.keys()", "$.m.keys().length()", "$.m.keys()[0]", "$.m.keys().first()", "$[?(@.m.keys() == 1)]",
    "$.m[?(@.keys())]", "$[?(@.m.keys())]", "$[?(@.m.keys() contains 'x')]", "$.m.keys().x", "$.m.x.keys().concat('!')",
)
add("store",
    "$[\u0661]", "$[\uff11]", "$.store.book[\u0661]", "$.store.book[\u0661:\u0663]", "$.store.book[-\u0661]",
    "$.store.book[\u0661,\u0662]", "$.store.book[\u0b6b]", "$['\\u004]", "$['\\u+041']", "$['\\u-001']", "$['\\uFFFF']",
    "$['\\ud83d\\ude00']", "$['\\u00E9']", "$['a\\x']", "$['a\\", "$['a\\']", "$[?(@.a == '\\u+041')]",
    "$.store.book[?(@.price in [8.95, \"8.95\"])].title", "$.store.book[?(@.title == \"Moby Dick\")].price",
    "$.store.book[?(@.title == 'Moby\\u0020Dick')].price", "$.store.book[?(@.title == 'Moby Dick' )].price",
    "$.store.book[?( @.title=='Moby Dick')].price", "$.store.book[?(@.title=='Moby Dick'&&@.price>1)].price",
    "$.store.book[?(@.title == 'Moby Dick'||@.price>20)].price", "$.store.book[?(@.price >= 8.95 && @.price <= 8.99)].title",
    "$.store.book[?(@.price > 8.95e0)].title", "$.store.book[?(@.price < 9E0)].title", "$.store.book[?(@.price < -1e-1)].title",
    "$.store.book[?(@.author =~ /.*rees/)].title", "$.store.book[?(@.author =~ /.*rees/i)].title",
    "$.store.book[?(@.author =~ /^nigel/im)].title", "$.store.book[?(@.author =~/N.*/ )].title",
    "$.store.book[?(@.author =~ /N.*/i && @.price > 1)].title", "$.store.book[?(@.author =~ /(N|E).*/)].author",
    "$.store.book[?(@.author =~ /[/)].author", "$.store.book[?(@.author =~ /a{2,1}/)].author",
    "$.store.book[?(@.author =~ /\\p{Lu}.*/)].author", "$.store.book[?(@.price =~ /8\\..*/)].price",
    "$.store.book[?(@.isbn =~ /.*-3/)].title", "$.store.book[?(@.nope =~ /.*/)].title",
    "$.store.book[?(@.category != 'fiction')].title", "$.store.book[?(!(@.category == 'fiction'))].title",
    "$.store.book[?(! (@.category == 'fiction'))].title", "$.store.book[?(!@.isbn && @.price > 9)].title",
    "$.store.book[?(@.isbn && @.price > 9)].title", "$.store.book[?(@.isbn || @.price > 9)].title",
    "$.store.book[?(@.isbn == null)].title", "$.store.book[?(@.isbn != null)].title",
    "$.store.book[?(@.price > 9)].author.length()", "$.store.book[?(@.price > 9)].length()",
    "$.store.book[?(@.price > 9)][0]", "$.store.book[?(@.price > 9)][*]", "$.store.book[?(@.price > 9)].*",
    "$.store.book[?(@.price > 9)]..price", "$.store.book[?(@.price > 9)]['price']",
    "$.store.book[?(@.price > 9)]['price','title']", "$.store.book[?(@.price > 9)].nope",
    "$.store.book[?(@.price > 9)].nope.x", "$.store.book[?(@.price > 9)].price[0]", "$.store.book[0][?(@.x)]",
    "$.store.book[*][?(@.x)]", "$.store.bicycle[?(@.color)][?(@.price)]", "$.store.bicycle[?(@.color)].price.length()",
    "$.store[?(@.length() == 4)]", "$.store.*[?(@.price > 10)].price", "$.*.book[?(@.price > 10)].price",
    "$[*].book[?(@.price > 10)].price", "$..book[?(@.price > 10)][?(@.isbn)].title",
    "$.store.book[?(@.price > 10)].title.concat(\"!\")", "$.store.book[*].title.concat(\"!\")",
    "$.store.book[?(@.title.concat('x') == 'Moby Dickx')].price", "$.store.book[?(@.price.max(20) == 20)].title",
    "$.store.book[?(@.price.min(9) == 9)].title", "$.store.book[?(@.price.avg(10) > 10)].title",
    "$.store.book[?(@.missing.avg() > 10)].title", "$.store.book[?(@.price.first() > 10)].title",
    "$.store.book[?($.store.book[0].price == 8.95)].title", "$.store.book[?($..price.min() == @.price)].title",
    "$.store.book[?(@.price == $.store.book[*].price.min())].title", "$.store.book[?(@.price in $.store.book[*].price)].title",
    "$.store.book[?(@.price in $..price)].title", "$.store.book[?(@ in $.store.book)].title",
    "$.store.book[?(@ == $.store.book[0])].title", "$.store.book[?(@.category in $.store.book[?(@.isbn)].category)].title",
    "$.store.book[?(@.title subsetof ['a'])]", "$.store.book[?(@.tags subsetof ['a'])]", "$.store.book[?(@.price anyof [8.95])]",
    "$.store.book[?(@['price'] > 10)].title", "$.store.book[?(@['price','title'])].title", "$.store.book[?(@[\"price\"] > 10)].title",
    "$.store.book[?(@.price>10)].title", "$.store.book[?(@.price>10&&@.price<20)].title", "$.store.book[?(@.price>-1)].title",
    "$.store.book[?(@.price> -1)].title", "$.store.book[?(@.price >-1)].title", "$.store.book[?(@.price >= -1)]",
    "$.store.book[?(@.price == 8.95 ) ].title", "$.store.book[ ?(@.price == 8.95)].title", "$.store.book[? (@.price == 8.95)].title",
    "$.store.book[?(@.price == 8.95)]  ", "$.store.book[?(@.price == 8.95)] .title", "$.store.book[?(@.price == 8.95)]title",
    "$.store.book[?(@.price == 8.95)]..title", "$.store.book[?(@.price == 8.95)][\"title\"]",
    "$.store.book[?(@.price == 8.95)].title[?(@ == 'x')]", "$.store.book[?(@.price == 8.95)].title.x",
    "$.store.book[?]", "$.store.book[?,?]", "$.store.book[ ? , ? ]", "$.store.book[?,x]", "$.store.book[?x]",
    "$.store.book[?(@.a)].x[?]", "$.store.book[?(@.price == 8.95) && @.x]", "$.store.book[?(@.price == 8.95) || (@.x)]",
    "$.store.book[?(@.price == 8.95) ]", "$.store.book[?(@.price == 8.95 )]", "$.store.book[?((@.price == 8.95) )]",
    "$.store.book[?( (@.price == 8.95))]", "$.store.book[?(((@.price == 8.95)))].title", "$.store.book[?((@.price == 8.95) && (@.isbn))].title",
    "$.store.book[?(@.price == 8.95 && (@.isbn || @.title))].title", "$.store.book[?(@.price == (8.95))].title",
    "$.store.book[?(@.price == 8.95 ) && (@.title)].title", "$.store.book[?(@.author.length() > 12 && @.author =~ /.*e.*/)].author",
    "$.store.book[?(@.author.length()>12)].author", "$.store.book[?(@.author.length()==15)].author",
    "$.store.book[?(@.author.length( ) == 15)].author", "$.store.book[?(@.author.length() == @.title.length())].author",
    "$.store.book[?(@.length() == 5)].title", "$.store.book[?(@.keys().length() == 5)].title",
    "$.store.book[?(@.*.length() == 5)].title", "$.store.book[?(@.sum() == 5)].title",
    "$.store.book[?(@.x.y.z == 5)].title", "$.store.book[?(@.price.x == 5)].title", "$.store.book[?(@.price[0] == 5)].title",
    "$.store.book[?(@.price.length() == 5)].title", "$.store.book[?(@.unknownfn() == 5)].title",
    "$.store.book[?(@ == 5)].title", "$.store.book[?(@ != 5)].title", "$.store.book[?($ != 5)].title",
    "$.store.book[?($.store == 5)].title", "$.store.book[?($.store != 5)].title", "$.store.book[?(@ empty false)].title",
    "$.store.book[?(@.title empty false)].title", "$.store.book[?(@.title size 9)].title", "$.store.book[?(@ size 5)].title",
    "$.store.book[?({} empty true)].title", "$.store.book[?([] empty true)].title", "$.store.book[?('' empty true)].title",
    "$.store.book[?([1] size 1)].title", "$.store.book[?({\"a\":1} size 1)].title", "$.store.book[?('ab' size 2)].title",
    "$.store.book[?(@.price in [8.95])]", "$.store.book[?(@.price in [ 8.95 , 8.99 ])].title",
    "$.store.book[?(@.price in [8.95,8.99] && @.isbn)].title", "$.store.book[?(@.category in ['fiction'] )].title",
    "$.store.book[?(@.category in 'fiction')].title", "$.store.book[?(@.category contains 'fic')].title",
    "$.store.book[?(@.category contains @.category)].title", "$.store.book[?(@.category nin ['fiction'])].title",
    "$.store.book[?(@.category anyof ['fiction'])].title", "$.store.book[?(['fiction'] anyof ['fiction'])].title",
    "$.store.book[?(['fiction'] subsetof ['fiction', 'x'])].title", "$.store.book[?(['fiction'] noneof ['x'])].title",
    "$.store.book[?(['fiction'] contains 'fiction')].title", "$.store.book[?(['a',['b']] contains 'a')].title",
    "$.store.book[?([1,{'a':1}] contains 1)].title", "$.store.book[?(['$.store'] contains 1)].title",
    "$.store.book[?(@.price in [1, [2]])].title", "$.store.book[?(@.price in [1, {}])].title",
    "$.store.book[?(1 in [1])].title", "$.store.book[?('a' in ['a'])].title", "$.store.book[?(true == true)].title",
    "$.store.book[?(null == null)].title", "$.store.book[?(null)].title", "$.store.book[?(true)].title",
    "$.store.book[?(@.price == null == null)].title", "$.store.book[?(@.price == 8.95 == true)].title",
    "$.store.book[?(@.price == 8.95 @.x)].title", "$.store.book[?(@.price ==8.95)].title", "$.store.book[?(@.price== 8.95)].title",
    "$.store.book[?(@.price =='8.95')].title", "$.store.book[?(@.title == 'it''s')].title", "$.store.book[?(@.title == \"it's\")].title",
    "$.store.book[?(@.title == 'Moby Dick' && @.title != 'x' && @.title =~ /M.*/ && @.price < 10 && @.isbn)].title",
)
add("keys", "$[?(@ == 1)]", "$.*.length()", "$..*", "$[*]", "$['a','b','c','d','zz']", "$['\\u004']", "$[' a']", "$['a ']",
    "$[\"a\",'b']", "$['a\"','b']", "$['a\\\\']", "$['\\\\']", "$['\\\"']", "$['\\u0022']", "$['\\'\\'']", "$['q\\'uote','a']")

# ------------------------------------------------------------------ seeded fuzzing of the path grammar
import random
rnd = random.Random(int(os.environ.get("FUZZ_SEED", "20261203")))
FUZZ_N = int(os.environ.get("FUZZ_N", "1500"))
atoms = ["$", "@", ".", "..", "a", "b", "*", "[", "]", "'", "\"", "(", ")", "?", "@", ",", ":", "-", "1", "0", "2", " ",
         "x", ".length()", ".sum()", "[0]", "[*]", "[-1]", "[1:]", "[:2]", "['a']", "['a','b']", "[?(@.a)]",
         "[?(@.a > 1)]", "[?(@ == 2)]", "==", "!", "&&", "||", "/", "i", "{", "}", "\\", "in", "$.a", "e", "9", "\t", "\u00e9"]
fuzz_docs = ["nested", "deep", "objarr", "matrix", "arr", "keys"]
for i in range(FUZZ_N):
    n = rnd.randint(1, 8)
    p = "".join(rnd.choice(atoms) for _ in range(n))
    if rnd.random() < 0.7:
        p = "$" + p
    add(rnd.choice(fuzz_docs), p)
valid_seed = [c[1] for c in cases if c[0] in ("store", "nested", "types", "deep", "scan")]
for i in range(FUZZ_N):
    p = list(rnd.choice(valid_seed))
    for _ in range(rnd.randint(1, 3)):
        op = rnd.random()
        pos = rnd.randint(0, len(p))
        if op < 0.4 and p:
            del p[min(pos, len(p) - 1)]
        elif op < 0.8:
            p.insert(pos, rnd.choice("$@.[]'\"()?*,:- 0a!=<>~/&|{}\\e"))
        elif p:
            p[min(pos, len(p) - 1)] = rnd.choice("$@.[]'\"()?*,:- 0a!=<>~/&|{}\\e")
    add(rnd.choice(["store", "nested", "types", "deep", "scan"]), "".join(p))

# ------------------------------------------------------------------ seeded fuzzing of filter expressions
f_paths = ["@", "@.v", "@.id", "@.v[0]", "@.v.a", "@.nope", "@.v.length()", "@.v.sum()", "@.v.keys()", "@.v[*]", "@..a",
           "$.ref", "$.refs", "$.name", "$.items[0].v", "$.nope", "$.items[*].id", "$.items.length()", "@.v.first()",
           "@.v.concat()", "@['v','id']", "@.v.min()", "@.v.append(1)", "$.sum($.refs)", "@.v.length($.refs)"]
f_lits = ["1", "1.0", "-1", "0", "-0.0", "1e2", "'1'", "'abc'", "\"abc\"", "''", "true", "false", "null", "[1,2]", "[]",
          "{}", "{\"a\":1}", "['a','b']", "[1,'a',true,null]", "/a.*/", "/A/i", "/1/", "3000000000",
          "12345678901234567890123", "'$.x'", "['$.x']", "[[1]]", "2.5", "'a/b'", "[\"abc\",1]"]
f_ops = ["==", "!=", "===", "!==", "<", "<=", ">", ">=", "=~", "in", "nin", "contains", "size", "empty", "subsetof",
         "anyof", "noneof", "exists", "all", "type", "matches"]


def f_operand():
    return rnd.choice(f_paths) if rnd.random() < 0.5 else rnd.choice(f_lits)


def f_expr(d=0):
    r = rnd.random()
    if d < 2 and r < 0.15:
        return f_expr(d + 1) + rnd.choice([" && ", " || ", "&&", "||"]) + f_expr(d + 1)
    if d < 2 and r < 0.22:
        return "!(" + f_expr(d + 1) + ")"
    if d < 2 and r < 0.28:
        return "(" + f_expr(d + 1) + ")"
    if r < 0.38:
        return rnd.choice(["", "!"]) + rnd.choice(f_paths)
    return f_operand() + " " + rnd.choice(f_ops) + " " + f_operand()


for i in range(FUZZ_N // 2):
    add("types", "$.items[?(" + f_expr() + ")].id")
    add("types", "$..[?(" + f_expr() + ")]")

# ------------------------------------------------------------------ conformance suite fields
def dumps(v):
    if v is None:
        return "null"
    if v is True:
        return "true"
    if v is False:
        return "false"
    if isinstance(v, (int, decimal.Decimal)):
        return str(v)
    if isinstance(v, str):
        return json.dumps(v)
    if isinstance(v, list):
        return "[" + ",".join(dumps(x) for x in v) + "]"
    if isinstance(v, dict):
        return "{" + ",".join(json.dumps(k) + ":" + dumps(x) for k, x in v.items()) + "}"
    raise TypeError(v)


def walk_fields(node, out):
    if isinstance(node, dict):
        for k, v in node.items():
            if k == "field" and isinstance(v, str):
                out.add(v)
            walk_fields(v, out)
    elif isinstance(node, list):
        for v in node:
            walk_fields(v, out)


conf_docs = {}
seen = set()
for f in sorted(glob.glob(os.path.join(REPO, "conformance", "cases", "*.json"))):
    data = json.load(open(f, encoding="utf-8"), parse_float=decimal.Decimal)
    for case in data["cases"]:
        fields = set()
        walk_fields(case.get("filter"), fields)
        for p in case.get("payloads", []) or []:
            if "payload" not in p:
                continue
            text = dumps(p["payload"])
            name = conf_docs.get(text)
            if name is None:
                name = "conf%d" % len(conf_docs)
                conf_docs[text] = name
                docs[name] = text
            for field in sorted(fields):
                if (name, field) not in seen:
                    seen.add((name, field))
                    cases.append([name, field])
        if not case.get("payloads"):
            for field in sorted(fields):
                if ("store", field) not in seen:
                    seen.add(("store", field))
                    cases.append(["store", field])

# de-duplicate while keeping order
uniq, s = [], set()
for c in cases:
    t = tuple(c)
    if t not in s:
        s.add(t)
        uniq.append(c)

with open(os.environ.get("CORPUS_OUT", os.path.join(HERE, "corpus.json")), "w", encoding="utf-8") as fh:
    json.dump({"docs": docs, "cases": uniq}, fh, ensure_ascii=True, indent=0)
print(len(docs), "docs,", len(uniq), "cases")
