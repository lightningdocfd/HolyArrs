package irc

import (
	"errors"
	"fmt"
	"regexp"
)

// Limits on a rule, so a stored rule cannot cost much to run.
const (
	maxRuleLines     = 12
	maxPatternBytes  = 2000
	maxMessageBytes  = 2000
	defaultMultiline = 3000 // milliseconds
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
	res := make([]*regexp.Regexp, len(r.Lines))
	groups := map[string]bool{}
	for i, lp := range r.Lines {
		if len(lp.Pattern) > maxPatternBytes {
			return nil, nil, r.invalid("line %d pattern is over %d bytes", i+1, maxPatternBytes)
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
	return res, tpl, nil
}

// variable returns the variable name that feeds a release field.
func (r Rule) variable(field string) string {
	if v := r.Fields[field]; v != "" {
		return v
	}
	return field
}
