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
	maxPatternBytes  = 2000
	maxMessageBytes  = 2000
	defaultMultiline = 3000 // milliseconds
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
	for _, list := range [][]string{r.Channels, r.Announcers} {
		for _, e := range list {
			if strings.TrimSpace(e) == "" {
				return nil, nil, r.invalid("empty channel or announcer entry")
			}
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
	if !groups[r.variable("title")] {
		return nil, nil, r.invalid("no title group")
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
