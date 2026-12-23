package util

const (
	maxPluralDepth = 64
	maxPluralNodes = 511
)

type pluralExpr struct {
	pluralToken
	args   [3]*pluralExpr // condition, true and false for ?:, otherwise operands in order
	height int
}

type pluralParser struct {
	tokens []pluralToken
	nodes  int
}

func parsePlural(expr string) (*pluralExpr, error) {
	tokens, err := lexPlural(expr)
	if err != nil {
		return nil, err
	}
	p := pluralParser{tokens: tokens}
	root, err := p.expression(1, 1)
	if err == nil && len(p.tokens) != 0 {
		return nil, errPluralSyntax
	}
	return root, err
}

var pluralPrecedence = map[string]int{
	"?": 1, "||": 2, "&&": 3,
	"==": 4, "!=": 4,
	"<": 5, "<=": 5, ">": 5, ">=": 5,
	"+": 6, "-": 6,
	"*": 7, "/": 7, "%": 7,
	"!": 8,
}

func (p *pluralParser) take(kind string) bool {
	if len(p.tokens) == 0 || p.tokens[0].kind != kind {
		return false
	}
	p.tokens = p.tokens[1:]
	return true
}

// Bound tree height separately from parser recursion. A left-associative
// chain grows the tree even when parsed in a loop.
func (p *pluralParser) node(tok pluralToken, args ...*pluralExpr) (*pluralExpr, error) {
	height := 1
	for _, arg := range args {
		height = max(height, arg.height+1)
	}
	if height > maxPluralDepth || p.nodes == maxPluralNodes {
		return nil, errPluralLimit
	}
	p.nodes++
	node := &pluralExpr{pluralToken: tok, height: height}
	copy(node.args[:], args)
	return node, nil
}

func (p *pluralParser) expression(minPrec, depth int) (*pluralExpr, error) {
	if depth > maxPluralDepth {
		return nil, errPluralLimit
	}
	if len(p.tokens) == 0 {
		return nil, errPluralSyntax
	}
	tok := p.tokens[0]
	p.tokens = p.tokens[1:]
	var left *pluralExpr
	var err error
	switch tok.kind {
	case "n", "number":
		left, err = p.node(tok)
	case "(":
		left, err = p.expression(1, depth+1)
		if err == nil && !p.take(")") {
			return nil, errPluralSyntax
		}
	case "!":
		var arg *pluralExpr
		arg, err = p.expression(pluralPrecedence["!"], depth+1)
		if err != nil {
			return nil, err
		}
		left, err = p.node(tok, arg)
	default:
		return nil, errPluralSyntax
	}

	for err == nil && len(p.tokens) > 0 {
		op := p.tokens[0]
		prec := pluralPrecedence[op.kind]
		if prec < minPrec || op.kind == "!" {
			break
		}
		p.tokens = p.tokens[1:]
		var middle *pluralExpr
		next := prec + 1
		if op.kind == "?" {
			middle, err = p.expression(1, depth+1)
			if err != nil {
				return nil, err
			}
			if !p.take(":") {
				return nil, errPluralSyntax
			}
			next = prec // right-associative
		}
		var right *pluralExpr
		right, err = p.expression(next, depth+1)
		if err != nil {
			return nil, err
		}
		if middle != nil {
			left, err = p.node(op, left, middle, right)
		} else {
			left, err = p.node(op, left, right)
		}
	}
	return left, err
}
