package billingexpr

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

// ErrNotScalable means an expression has a part whose price cannot be
// multiplied by editing its numbers.
var ErrNotScalable = errors.New("billing expression cannot be rescaled")

// ScalePrices multiplies every price in an expression by factor and keeps the
// rest of its text: conditions, tier names and request multipliers. For a
// product exactly one side is scaled, so the result is factor times the
// original for every request, apart from rounding. Prices keep at least 4
// decimals and at least 4 significant digits.
func ScalePrices(exprStr string, factor float64) (string, error) {
	if !(factor > 0) || math.IsInf(factor, 0) {
		return "", fmt.Errorf("invalid price factor %v", factor)
	}
	_, body := ParseExprVersion(exprStr)
	prefix := strings.TrimSuffix(exprStr, body)
	tree, err := parser.Parse(body)
	if err != nil {
		return "", err
	}
	numbers, err := priceNumbers(tree.Node)
	if err != nil {
		return "", err
	}
	source := []rune(body)
	var scaled strings.Builder
	scaled.WriteString(prefix)
	end := 0
	for _, node := range numbers {
		value, _ := requestRuleNumber(node)
		location := node.Location()
		if location.From < end || location.To > len(source) {
			return "", ErrNotScalable
		}
		if written, err := strconv.ParseFloat(string(source[location.From:location.To]), 64); err != nil || written != value {
			return "", ErrNotScalable
		}
		scaled.WriteString(string(source[end:location.From]))
		scaled.WriteString(formatScaledPrice(value * factor))
		end = location.To
	}
	scaled.WriteString(string(source[end:]))
	result := scaled.String()
	if _, err := CompileFromCache(result); err != nil {
		return "", err
	}
	return result, nil
}

// priceNumbers returns, in source order, the numbers to multiply so that the
// value of node is multiplied.
func priceNumbers(node ast.Node) ([]ast.Node, error) {
	switch node := node.(type) {
	case *ast.IntegerNode, *ast.FloatNode:
		return []ast.Node{node}, nil
	case *ast.UnaryNode:
		if node.Operator == "-" || node.Operator == "+" {
			return priceNumbers(node.Node)
		}
	case *ast.ConditionalNode:
		return priceNumbersOfAll(node.Exp1, node.Exp2)
	case *ast.BinaryNode:
		switch node.Operator {
		case "+", "-":
			return priceNumbersOfAll(node.Left, node.Right)
		case "/":
			return priceNumbers(node.Left)
		case "*":
			for _, side := range []ast.Node{node.Left, node.Right} {
				if _, ok := requestRuleNumber(side); ok {
					return priceNumbers(side)
				}
			}
			if numbers, err := priceNumbers(node.Left); err == nil {
				return numbers, nil
			}
			return priceNumbers(node.Right)
		}
	case *ast.CallNode:
		callee, ok := node.Callee.(*ast.IdentifierNode)
		if !ok {
			break
		}
		switch {
		case callee.Value == "tier" && len(node.Arguments) == 2:
			return priceNumbers(node.Arguments[1])
		case callee.Value == "fixed" && len(node.Arguments) == 1:
			return priceNumbers(node.Arguments[0])
		}
	}
	return nil, ErrNotScalable
}

func priceNumbersOfAll(nodes ...ast.Node) ([]ast.Node, error) {
	var all []ast.Node
	for _, node := range nodes {
		numbers, err := priceNumbers(node)
		if err != nil {
			return nil, err
		}
		all = append(all, numbers...)
	}
	return all, nil
}

func formatScaledPrice(value float64) string {
	if value == 0 {
		return "0"
	}
	decimals := max(4, 3-int(math.Floor(math.Log10(math.Abs(value)))))
	text := strconv.FormatFloat(value, 'f', decimals, 64)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}
