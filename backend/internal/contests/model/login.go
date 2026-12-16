package contestsmodel

import (
	"fmt"
	"regexp"
	"strings"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"
)

var (
	contestLoginRegex     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	reservedContestLogins = map[string]struct{}{
		"problems":      {},
		"teams":         {},
		"members":       {},
		"settings":      {},
		"submit":        {},
		"mysubmissions": {},
		"submissions":   {},
		"monitor":       {},
	}
)

func isReservedContestLogin(login string) bool {
	_, isReserved := reservedContestLogins[login]
	return isReserved
}

func ValidateLogin(login string) error {
	if len(login) < 3 || len(login) > 64 {
		return pkg.AtField("/login", pkg.Invalid(pkg.ErrLength, "contest login must be between 3 and 64 characters", map[string]any{"min": 3, "max": 64}))
	}
	if !contestLoginRegex.MatchString(login) {
		return pkg.AtField("/login", pkg.Invalid(pkg.ErrFormat, "contest login must contain only lowercase alphanumeric characters and hyphens, and cannot start or end with a hyphen", nil))
	}
	if isReservedContestLogin(login) {
		return pkg.AtField("/login", pkg.Invalid(pkg.ErrReserved, fmt.Sprintf("contest login '%s' is reserved", login), nil))
	}
	return nil
}

var nonAlphaNumRegex = regexp.MustCompile(`[^a-z0-9]+`)

var cyrillicToLatinMap = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "j", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
	'А': "a", 'Б': "b", 'В': "v", 'Г': "g", 'Д': "d", 'Е': "e", 'Ё': "yo",
	'Ж': "zh", 'З': "z", 'И': "i", 'Й': "j", 'К': "k", 'Л': "l", 'М': "m",
	'Н': "n", 'О': "o", 'П': "p", 'Р': "r", 'С': "s", 'Т': "t", 'У': "u",
	'Ф': "f", 'Х': "kh", 'Ц': "ts", 'Ч': "ch", 'Ш': "sh", 'Щ': "shch",
	'Ъ': "", 'Ы': "y", 'Ь': "", 'Э': "e", 'Ю': "yu", 'Я': "ya",
	'і': "i", 'І': "i", 'ї': "yi", 'Ї': "yi", 'є': "ye", 'Є': "ye", 'ґ': "g", 'Ґ': "g",
	'ў': "u", 'Ў': "u",
}

func transliterateCyrillic(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if tr, ok := cyrillicToLatinMap[r]; ok {
			sb.WriteString(tr)
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func LoginFromTitle(title string) string {
	transliterated := transliterateCyrillic(title)
	slug := strings.ToLower(transliterated)
	slug = nonAlphaNumRegex.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if len(slug) < 3 {
		return SuffixedLogin("contest")
	}
	slug = strings.TrimRight(slug[:min(len(slug), 64)], "-")
	if isReservedContestLogin(slug) {
		return SuffixedLogin(slug)
	}
	return slug
}

func SuffixedLogin(base string) string {
	suffix := "-" + uuid.New().String()[:8]
	return strings.TrimRight(base[:min(len(base), 64-len(suffix))], "-") + suffix
}
