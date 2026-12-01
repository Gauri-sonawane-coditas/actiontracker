package followup

import (
	"regexp"
	"strings"

	"actiontrack/internal/core/config"
	"actiontrack/internal/core/errs"
)

var placeholderRe = regexp.MustCompile(`\{([^{}]*)\}`)

// diacritics maps accented letters to their plain form (the standard library
// has no Unicode normaliser, so the common Latin letters are listed).
var diacritics = func() *strings.Replacer {
	groups := map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ďđ", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ",
		"i": "ìíîïĩīĭįı", "j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏő",
		"r": "ŕŗř", "s": "śŝşš", "t": "ţťŧ", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
	}
	var pairs []string
	for plain, accented := range groups {
		for _, r := range accented {
			pairs = append(pairs, string(r), plain)
		}
	}
	pairs = append(pairs, "ß", "ss", "æ", "ae", "œ", "oe")
	return strings.NewReplacer(pairs...)
}()

// part normalises one name part for an address: lower case, diacritics and
// apostrophes removed (SP-FUP-10).
func part(s string) string {
	s = strings.ToLower(s)
	s = diacritics.Replace(s)
	s = strings.NewReplacer("'", "", "’", "", "`", "", " ", "").Replace(s)
	return s
}

// deriveAddress returns the recipient address for a person (SP-FUP-10) and
// the config source it came from.
func deriveAddress(name string, cfg *config.Config) (addr, source string, err error) {
	for k, v := range cfg.EmailOverrides {
		if strings.EqualFold(strings.Join(strings.Fields(k), " "), name) {
			return validAddress(v, "email.overrides")
		}
	}
	tpl := cfg.EmailAddressTemplate
	needLast, needDomain := false, false
	for _, m := range placeholderRe.FindAllStringSubmatch(tpl, -1) {
		switch m[1] {
		case "first":
		case "last":
			needLast = true
		case "domain":
			needDomain = true
		default:
			return "", "", errs.Invalidf("unknown placeholder {%s} in email.address_template; use {first}, {last} and {domain}", m[1])
		}
	}
	if needDomain && cfg.EmailDomain == "" {
		return "", "", errs.Invalidf("email domain not configured. Set email.domain in the config file (see --config).")
	}
	words := strings.Fields(name)
	first, last := part(words[0]), part(strings.Join(words[1:], " "))
	if needLast && last == "" {
		return "", "", errs.NotFoundf("cannot derive an address for '%s': no surname. Add an entry to email.overrides.", name)
	}
	out := strings.NewReplacer("{first}", first, "{last}", last, "{domain}", cfg.EmailDomain).Replace(tpl)
	return validAddress(out, "email.address_template")
}

func validAddress(a, source string) (string, string, error) {
	a = strings.TrimSpace(a)
	at := strings.Index(a, "@")
	if a == "" || strings.Count(a, "@") != 1 || at == 0 || at == len(a)-1 || strings.ContainsAny(a, " \t\r\n") {
		return "", "", errs.Invalidf("invalid address '%s' from %s: it must look like name@domain", a, source)
	}
	return a, source, nil
}
