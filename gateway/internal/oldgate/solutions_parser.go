package oldgate

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// ParseSolutionsHTML parses xelez/gate's <table class="list"> solutions status page
// (inc/templates/front/tester/modules/Informatics/solutions_form) into normalized Submission rows.
func ParseSolutionsHTML(r io.Reader) ([]Submission, error) {
	subs, _, err := ParseSolutionsPageHTML(r)
	return subs, err
}

// ParseSolutionsPageHTML parses a single solutions page and also returns the highest pageid found in pagination links.
func ParseSolutionsPageHTML(r io.Reader) ([]Submission, int, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 8<<20))
	if err != nil {
		return nil, 1, fmt.Errorf("read solutions HTML: %w", err)
	}
	body := string(raw)
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, 1, fmt.Errorf("parse solutions HTML: %w", err)
	}
	table := findSolutionsTable(doc)
	if table == nil {
		if strings.Contains(body, "еще никто задач не сдавал") || strings.Contains(body, "ничего не удовлетворяет") {
			return nil, 1, nil
		}
		return nil, 1, fmt.Errorf("solutions table (<table class=\"list\">) not found in HTML")
	}

	maxPage := findMaxPageID(doc)

	var subs []Submission
	for _, tr := range collectTRs(table) {
		if hasClass(tr, "h") {
			continue
		}
		cells := directChildren(tr, "td")
		if len(cells) < 5 {
			continue
		}

		// td[1]: participant (<a href="...?id=101">Name</a>)
		oldUserID := extractUserIDFromCell(cells[1])
		userName := strings.TrimSpace(textContent(cells[1]))

		// td[2]: problem ("A. <a href='?page=problems&act=view&id=10'>Name</a>")
		oldProblemID := extractUserIDFromCell(cells[2])
		letter, _ := parseProblemOptionLabel(strings.TrimSpace(textContent(cells[2])))

		// td[4]: result / verdict
		rawResult := strings.TrimSpace(textContent(cells[4]))
		status, verdict := parseOldResultCell(rawResult)

		var points float64
		if len(cells) >= 6 {
			if p, err := strconv.ParseFloat(strings.TrimSpace(textContent(cells[5])), 64); err == nil {
				points = p
			}
		}

		// Optional submission id from action links in last cell.
		subID := extractUserIDFromCell(cells[len(cells)-1])

		subs = append(subs, Submission{
			ID:            subID,
			ProblemID:     oldProblemID,
			ProblemLetter: letter,
			UserID:        oldUserID,
			UserName:      userName,
			Status:        status,
			Verdict:       verdict,
			Points:        points,
		})
	}
	return subs, maxPage, nil
}

func findMaxPageID(doc *html.Node) int {
	maxPage := 1
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			if raw := extractQueryParam(attr(n, "href"), "pageid", "page"); raw != "" {
				if p, err := strconv.Atoi(raw); err == nil && p > maxPage {
					maxPage = p
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return maxPage
}

func findSolutionsTable(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "table" && hasClass(n, "list") {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findSolutionsTable(c); found != nil {
			return found
		}
	}
	return nil
}

func parseOldResultCell(raw string) (status int, verdict string) {
	upper := strings.ToUpper(strings.TrimSpace(raw))
	if upper == "" || strings.Contains(upper, "ОЧЕРЕД") || strings.Contains(upper, "ТЕСТИР") ||
		strings.Contains(upper, "QUEUE") || strings.Contains(upper, "WAIT") || strings.Contains(upper, "RUN") {
		return 1, "PENDING"
	}
	for _, code := range []string{"OK", "AC", "CE", "WA", "TL", "TLE", "ML", "MLE", "RE", "RTE", "PE", "IE", "OL", "IL"} {
		if upper == code || strings.HasPrefix(upper, code+" ") || strings.HasPrefix(upper, code+"(") || strings.Contains(upper, "("+code+")") {
			return 2, code
		}
	}
	// Handle Russian labels commonly rendered by xelez/gate TaskStatus().
	switch {
	case strings.Contains(upper, "ПРИНЯТ"), strings.Contains(upper, "ЗАЧТЕН"):
		return 2, "OK"
	case strings.Contains(upper, "ОШИБКА КОМПИЛЯЦ"):
		return 2, "CE"
	case strings.Contains(upper, "НЕПРАВИЛЬН") || strings.Contains(upper, "НЕВЕРН"):
		return 2, "WA"
	case strings.Contains(upper, "ВРЕМЕН"):
		return 2, "TL"
	case strings.Contains(upper, "ПАМЯТ"):
		return 2, "ML"
	case strings.Contains(upper, "ВЫПОЛНЕН"):
		return 2, "RE"
	case strings.Contains(upper, "ФОРМАТ"):
		return 2, "PE"
	}
	return 2, upper
}
