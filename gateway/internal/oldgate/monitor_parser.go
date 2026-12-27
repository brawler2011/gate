package oldgate

import (
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// ParseMonitorHTML parses xelez/gate monitor.acm or monitor.kirov HTML into normalized rows.
func ParseMonitorHTML(r io.Reader, scoring string) ([]MonitorRow, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse monitor HTML: %w", err)
	}
	table := findMonitorTable(doc)
	if table == nil {
		return nil, fmt.Errorf("monitor table not found in HTML")
	}

	var rows []MonitorRow
	for _, tr := range collectTRs(table) {
		if hasClass(tr, "stat") {
			break
		}
		cells := directChildren(tr, "td")
		if len(cells) < 3 {
			continue
		}
		if !hasClass(cells[0], "first") || !hasClass(cells[1], "user") {
			continue
		}
		place, err := strconv.Atoi(strings.TrimSpace(textContent(cells[0])))
		if err != nil {
			continue
		}
		userName := strings.TrimSpace(textContent(cells[1]))
		oldUserID := extractUserIDFromCell(cells[1])

		row := MonitorRow{
			Place:     place,
			OldUserID: oldUserID,
			UserName:  userName,
		}

		switch scoring {
		case "kirov":
			last := strings.TrimSpace(textContent(cells[len(cells)-1]))
			if v, err := strconv.ParseFloat(last, 64); err == nil {
				row.TotalScore = v
			}
		default: // "acm"
			if len(cells) < 4 {
				continue
			}
			solvedStr := strings.TrimSpace(textContent(cells[len(cells)-2]))
			penaltyStr := strings.TrimSpace(textContent(cells[len(cells)-1]))
			if v, err := strconv.Atoi(solvedStr); err == nil {
				row.Solved = v
			}
			if v, err := strconv.ParseInt(penaltyStr, 10, 64); err == nil {
				row.Penalty = v
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func findMonitorTable(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "div" && attr(n, "id") == "monitor" {
		if t := findFirstTag(n, "table"); t != nil {
			return t
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findMonitorTable(c); found != nil {
			return found
		}
	}
	return nil
}

func findFirstTag(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirstTag(c, tag); found != nil {
			return found
		}
	}
	return nil
}

func collectTRs(n *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.ElementNode && cur.Data == "tr" {
			out = append(out, cur)
			return
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

func directChildren(n *html.Node, tag string) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			out = append(out, c)
		}
	}
	return out
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, cls string) bool {
	for _, field := range strings.Fields(attr(n, "class")) {
		if field == cls {
			return true
		}
	}
	return false
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func extractUserIDFromCell(td *html.Node) string {
	a := findFirstTag(td, "a")
	if a == nil {
		return ""
	}
	href := attr(a, "href")
	if href == "" {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if id := u.Query().Get("id"); id != "" {
		return id
	}
	return u.Query().Get("uid")
}
