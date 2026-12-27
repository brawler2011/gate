package oldgate

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var skipIDRe = regexp.MustCompile(`skipId=(\d+)`)

// ParseProfilePageHTML extracts OldUserID, Username, and DisplayName from xelez/gate's /login/profile/ page.
func ParseProfilePageHTML(r io.Reader) (oldUserID, username, displayName string, err error) {
	raw, err := io.ReadAll(io.LimitReader(r, 2<<20))
	if err != nil {
		return "", "", "", err
	}
	body := string(raw)
	if m := skipIDRe.FindStringSubmatch(body); len(m) == 2 {
		oldUserID = m[1]
	}

	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return oldUserID, "", "", fmt.Errorf("parse profile HTML: %w", err)
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "tr" {
			cells := directChildren(n, "td")
			if len(cells) >= 2 {
				label := strings.TrimSpace(textContent(cells[0]))
				val := strings.TrimSpace(textContent(cells[1]))
				if strings.Contains(label, "Имя пользователя") && displayName == "" {
					displayName = val
				} else if label == "Логин" && username == "" {
					username = val
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return oldUserID, username, displayName, nil
}

// ErrSessionInvalid indicates the mirrored Cookie is not authenticated or the contest submit form is unavailable.
var ErrSessionInvalid = errors.New("old gate session is not authenticated or submit form is closed")

type ProblemOption struct {
	Letter string `json:"letter"`
	Title  string `json:"title"`
}

// SubmitPageInfo holds user, contest, and problem metadata extracted from xelez/gate's /tester/?page=submit HTML.
type SubmitPageInfo struct {
	OldUserID    string                   `json:"old_user_id"`
	Username     string                   `json:"username"`
	DisplayName  string                   `json:"display_name"`
	OldContestID string                   `json:"old_contest_id"`
	Problems     map[string]ProblemOption `json:"problems"` // old_problem_id -> {letter, title}
}

// ParseSubmitPageHTML parses xelez/gate's submit page HTML rendered for a logged-in student's Cookie.
func ParseSubmitPageHTML(r io.Reader) (*SubmitPageInfo, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse submit page HTML: %w", err)
	}

	info := &SubmitPageInfo{
		Problems: map[string]ProblemOption{},
	}

	var foundProblemSelect bool
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "select":
				if attr(n, "name") == "problem_id" {
					foundProblemSelect = true
					for _, opt := range directChildren(n, "option") {
						val := strings.TrimSpace(attr(opt, "value"))
						if val == "" {
							continue
						}
						letter, title := parseProblemOptionLabel(strings.TrimSpace(textContent(opt)))
						info.Problems[val] = ProblemOption{Letter: letter, Title: title}
					}
				}
			case "a":
				href := attr(n, "href")
				// Extract logged-in user info from xelez/gate profile link (e.g. /users/?act=view&id=101 or data-user-id).
				if info.OldUserID == "" && isUserProfileHref(href) {
					if uid := extractQueryParam(href, "id", "uid"); uid != "" {
						info.OldUserID = uid
						info.DisplayName = strings.TrimSpace(textContent(n))
						if login := attr(n, "data-username"); login != "" {
							info.Username = login
						}
					}
				}
				// Extract active contest_id if present in contest links.
				if info.OldContestID == "" && isContestHref(href) {
					if cid := extractQueryParam(href, "contest_id", "cid"); cid != "" {
						info.OldContestID = cid
					}
				}
			case "meta":
				// Support explicit meta tags if present in a fork/template.
				switch attr(n, "name") {
				case "gate-user-id":
					if v := strings.TrimSpace(attr(n, "content")); v != "" {
						info.OldUserID = v
					}
				case "gate-username":
					if v := strings.TrimSpace(attr(n, "content")); v != "" {
						info.Username = v
					}
				case "gate-contest-id":
					if v := strings.TrimSpace(attr(n, "content")); v != "" {
						info.OldContestID = v
					}
				}
			case "input":
				if attr(n, "name") == "contest_id" && info.OldContestID == "" {
					info.OldContestID = strings.TrimSpace(attr(n, "value"))
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	if !foundProblemSelect {
		return nil, ErrSessionInvalid
	}
	return info, nil
}

// parseProblemOptionLabel parses xelez/gate's "<option value='10'>A. Problem Name</option>".
func parseProblemOptionLabel(label string) (letter, title string) {
	if idx := strings.Index(label, "."); idx > 0 && idx <= 3 {
		cand := strings.TrimSpace(label[:idx])
		if isASCIIUpperLetters(cand) {
			return cand, strings.TrimSpace(label[idx+1:])
		}
	}
	return "", label
}

func isASCIIUpperLetters(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

func isUserProfileHref(href string) bool {
	l := strings.ToLower(href)
	return strings.Contains(l, "user") && (strings.Contains(l, "id=") || strings.Contains(l, "uid="))
}

func isContestHref(href string) bool {
	l := strings.ToLower(href)
	return strings.Contains(l, "contest_id=") || strings.Contains(l, "cid=")
}

func extractQueryParam(href string, names ...string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	q := u.Query()
	for _, name := range names {
		if v := strings.TrimSpace(q.Get(name)); v != "" {
			return v
		}
	}
	return ""
}
