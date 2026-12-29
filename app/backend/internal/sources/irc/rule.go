package irc

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
)

// Limits on a rule, so a stored rule cannot cost much to run.
const (
	maxRuleLines     = 12
	maxFreeWords     = 20
	maxFreeWordBytes = 40
	maxPatternBytes  = 2000
	maxMessageBytes  = 2000
	defaultMultiline = 3000   // milliseconds
	maxMultiline     = 600000 // milliseconds; a longer wait is a typo, and the product must not overflow
	// maxRuleInsts caps the compiled program size of all patterns of a rule
	// together. Matching costs about program size times text length, and a
	// short pattern such as "(a|aa){1000}" compiles to thousands of steps
	// and tens of megabytes, so the source length alone does not bound it.
	maxRuleInsts = 4000
)

// ErrInvalidRule is returned by NewMatcher for a rule that cannot work.
var ErrInvalidRule = errors.New("irc: invalid rule")

// LinePattern is one line of an announce.
type LinePattern struct {
	// Pattern is an RE2 expression; its named groups become variables.
	Pattern string `json:"pattern"`
	// Optional lets the announce continue when this line is missing.
	Optional bool `json:"optional,omitempty"`
}

// Rule describes how to read one announcer's messages. It is plain data so
// it can be stored and edited.
type Rule struct {
	Name       string        `json:"name"`
	Channels   []string      `json:"channels"`
	Announcers []string      `json:"announcers"`
	Lines      []LinePattern `json:"lines"`
	// MultilineTimeoutMS is how long the next line of a multi line announce
	// may take. Zero means three seconds.
	MultilineTimeoutMS int `json:"multiline_timeout_ms,omitempty"`
	// AcceptNotice lets NOTICE lines count as announcements. By default only
	// PRIVMSG does, because services and other bots answer in notices.
	AcceptNotice bool `json:"accept_notice,omitempty"`
	// URL is the template for the torrent address, with {name} and
	// {name|raw} holes filled from variables.
	URL string `json:"url"`
	// Fields maps a release field (title, size, category, indexer,
	// uploader, tags, infohash, freeleech, freeleech_percent) to the
	// variable that feeds it. A field not listed reads the variable of the
	// same name.
	Fields map[string]string `json:"fields,omitempty"`
	// SecretFields names variables, such as a passkey in a download link,
	// that are used for the URL but left out of Release.Vars. Variables
	// whose names look like secrets (passkey, token, secret, key, pass...)
	// are left out as well.
	SecretFields []string `json:"secret_fields,omitempty"`
	// FreeWords are further values of the freeleech group that mean free,
	// beside the default words. Letter case is ignored.
	FreeWords []string `json:"free_words,omitempty"`
}

// releaseFields are the names Rule.Fields may map.
var releaseFields = map[string]bool{
	"title": true, "size": true, "category": true, "indexer": true, "uploader": true,
	"tags": true, "infohash": true, "freeleech": true, "freeleech_percent": true,
}

// clone copies the rule so later edits by the caller cannot reach a running
// matcher.
func (r Rule) clone() Rule {
	r.Channels = append([]string(nil), r.Channels...)
	r.Announcers = append([]string(nil), r.Announcers...)
	r.Lines = append([]LinePattern(nil), r.Lines...)
	r.SecretFields = append([]string(nil), r.SecretFields...)
	r.FreeWords = append([]string(nil), r.FreeWords...)
	if r.Fields != nil {
		f := make(map[string]string, len(r.Fields))
		for k, v := range r.Fields {
			f[k] = v
		}
		r.Fields = f
	}
	return r
}

// secretName says whether a variable name looks like a credential.
func secretName(n string) bool {
	l := strings.ToLower(n)
	return l == "key" || strings.HasPrefix(l, "pass") || containsAny(l, "passkey", "token", "secret", "apikey", "authkey")
}

func (r Rule) invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRule, fmt.Sprintf(format, args...))
}

// compile checks the rule and builds its regular expressions.
func (r Rule) compile() ([]*regexp.Regexp, template, error) {
	if len(r.Lines) == 0 {
		return nil, nil, r.invalid("no line patterns")
	}
	if len(r.Lines) > maxRuleLines {
		return nil, nil, r.invalid("more than %d lines", maxRuleLines)
	}
	if len(r.Channels) == 0 || len(r.Announcers) == 0 {
		return nil, nil, r.invalid("a rule needs at least one channel and one announcer")
	}
	if r.MultilineTimeoutMS > maxMultiline {
		return nil, nil, r.invalid("multiline timeout is over %d ms", maxMultiline)
	}
	for _, list := range [][]string{r.Channels, r.Announcers} {
		for _, e := range list {
			if strings.TrimSpace(e) == "" {
				return nil, nil, r.invalid("empty channel or announcer entry")
			}
		}
	}
	if len(r.FreeWords) > maxFreeWords {
		return nil, nil, r.invalid("more than %d freeleech words", maxFreeWords)
	}
	for _, w := range r.FreeWords {
		if strings.TrimSpace(w) == "" || len(w) > maxFreeWordBytes {
			return nil, nil, r.invalid("a freeleech word is 1 to %d characters", maxFreeWordBytes)
		}
	}
	res := make([]*regexp.Regexp, len(r.Lines))
	groups := map[string]bool{}
	insts := 0
	for i, lp := range r.Lines {
		if len(lp.Pattern) > maxPatternBytes {
			return nil, nil, r.invalid("line %d pattern is over %d bytes", i+1, maxPatternBytes)
		}
		n, err := programSize(lp.Pattern)
		if err != nil {
			return nil, nil, r.invalid("line %d: %v", i+1, err)
		}
		if insts += n; insts > maxRuleInsts {
			return nil, nil, r.invalid("patterns are too costly to run (over %d steps)", maxRuleInsts)
		}
		re, err := regexp.Compile(lp.Pattern)
		if err != nil {
			return nil, nil, r.invalid("line %d: %v", i+1, err)
		}
		res[i] = re
		for _, n := range re.SubexpNames() {
			if n != "" {
				groups[n] = true
			}
		}
	}
	for field, target := range r.Fields {
		if !releaseFields[field] {
			return nil, nil, r.invalid("unknown field %q", field)
		}
		if target != "" && !groups[target] {
			return nil, nil, r.invalid("field %q maps to %q, which no pattern defines", field, target)
		}
	}
	if !groups[r.variable("title")] {
		return nil, nil, r.invalid("no title group")
	}
	for _, n := range r.SecretFields {
		if !validVarName(n) {
			return nil, nil, r.invalid("bad secret field name %q", n)
		}
	}
	tpl, err := parseTemplate(r.URL)
	if err != nil {
		return nil, nil, r.invalid("%v", err)
	}
	for _, n := range tpl.names() {
		if !groups[n] {
			return nil, nil, r.invalid("url uses {%s} but no pattern defines it", n)
		}
	}
	return res, tpl, nil
}

// variable returns the variable name that feeds a release field.
func (r Rule) variable(field string) string {
	if v := r.Fields[field]; v != "" {
		return v
	}
	return field
}

// programSize returns how many steps the pattern compiles to after repeats
// are expanded, which is what the matcher pays for on every message.
func programSize(pattern string) (int, error) {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return 0, err
	}
	prog, err := syntax.Compile(re.Simplify())
	if err != nil {
		return 0, err
	}
	return len(prog.Inst), nil
}
