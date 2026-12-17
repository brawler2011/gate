package statement

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// polygonClasses map the divs of Polygon's HTML statements to sections; the header and samples are left out,
// since limits and samples come from the problem itself.
var polygonClasses = map[string]string{
	"legend": "legend", "input-specification": "input", "output-specification": "output",
	"interaction": "interaction", "scoring": "scoring", "note": "notes",
}

// polygonMath is MathJax as Polygon configures it: $$$ inline, $$$$$$ display.
var polygonMath = regexp.MustCompile(`(?s)\$\$\$\$\$\$(.+?)\$\$\$\$\$\$|\$\$\$(.+?)\$\$\$`)

// SplitHTML cuts a Polygon HTML statement into section fragments with Polygon MathJax rewritten into pandoc math spans;
// a page without Polygon's sections becomes the legend.
func SplitHTML(page string) (map[string]string, error) {
	root, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("parse HTML statement: %w", err)
	}
	result := map[string]string{}
	var body *html.Node
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.DataAtom == atom.Body {
			body = n
		}
		if section, ok := polygonSection(n); ok {
			for c := n.FirstChild; c != nil; {
				next := c.NextSibling
				if !hasClass(c, "section-title") {
					rewriteMath(c)
				}
				c = next
			}
			var buf bytes.Buffer
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if !hasClass(c, "section-title") {
					if err := html.Render(&buf, c); err != nil {
						return fmt.Errorf("render HTML: %w", err)
					}
				}
			}
			result[section] += buf.String()
			return nil
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	if len(result) == 0 && body != nil {
		for c := body.FirstChild; c != nil; {
			next := c.NextSibling
			rewriteMath(c)
			c = next
		}
		var buf bytes.Buffer
		for c := body.FirstChild; c != nil; c = c.NextSibling {
			if err := html.Render(&buf, c); err != nil {
				return nil, fmt.Errorf("render HTML: %w", err)
			}
		}
		result["legend"] = buf.String()
	}
	return result, nil
}

// rewriteMath replaces Polygon's $$$/$$$$$$ formulas in text nodes with pandoc math spans, skipping code and scripts.
func rewriteMath(n *html.Node) {
	if n.Type == html.ElementNode {
		switch n.DataAtom {
		case atom.Code, atom.Pre, atom.Script, atom.Style:
			return
		}
	}
	if n.Type == html.TextNode {
		matches := polygonMath.FindAllStringSubmatchIndex(n.Data, -1)
		if len(matches) == 0 || n.Parent == nil {
			return
		}
		text := n.Data
		last := 0
		for _, m := range matches {
			if m[0] > last {
				n.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: text[last:m[0]]}, n)
			}
			class, formula := "math inline", ""
			if m[2] >= 0 {
				class, formula = "math display", `\[`+text[m[2]:m[3]]+`\]`
			} else {
				formula = `\(` + text[m[4]:m[5]] + `\)`
			}
			span := &html.Node{
				Type:     html.ElementNode,
				DataAtom: atom.Span,
				Data:     "span",
				Attr:     []html.Attribute{{Key: "class", Val: class}},
			}
			span.AppendChild(&html.Node{Type: html.TextNode, Data: formula})
			n.Parent.InsertBefore(span, n)
			last = m[1]
		}
		if last < len(text) {
			n.Data = text[last:]
		} else {
			n.Parent.RemoveChild(n)
		}
		return
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		rewriteMath(c)
		c = next
	}
}

func polygonSection(n *html.Node) (string, bool) {
	if n.DataAtom != atom.Div {
		return "", false
	}
	for _, class := range classes(n) {
		if section, ok := polygonClasses[class]; ok {
			return section, true
		}
	}
	return "", false
}

func hasClass(n *html.Node, class string) bool { return slices.Contains(classes(n), class) }

func classes(n *html.Node) []string {
	for _, a := range n.Attr {
		if a.Key == "class" {
			return strings.Fields(a.Val)
		}
	}
	return nil
}
