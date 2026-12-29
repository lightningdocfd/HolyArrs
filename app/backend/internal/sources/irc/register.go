package irc

import (
	"encoding/base64"
	"errors"
	"strings"
)

// saslChunk is the longest AUTHENTICATE payload piece the protocol allows.
const saslChunk = 400

// maxCaps bounds how many capability names are remembered.
const maxCaps = 512

type regState struct {
	capLS      map[string]string
	sentNick   bool // NICK and USER are out
	capAnswer  bool // the CAP LS list was received in full
	saslSent   bool
	saslDone   bool // the server confirmed the SASL login with 903
	registered bool
}

func (s *session) saslWanted() bool { return s.c.cfg.SASL.Account != "" }

// startRegistration opens the exchange. NICK and USER wait for CAP END so
// the server holds registration open while capabilities are settled.
func (s *session) startRegistration() error {
	s.reg.capLS = map[string]string{}
	if pw := s.c.cfg.ServerPassword; pw != "" {
		if err := s.w.send("PASS", pw); err != nil {
			return err
		}
	}
	if err := s.w.send("CAP", "LS", "302"); err != nil {
		return err
	}
	s.after(s.c.tim.RegisterWait, func() error {
		if s.reg.registered {
			return nil
		}
		return errors.New("irc: no welcome before the registration deadline")
	})
	// Some servers ignore CAP entirely; do not wait for them forever.
	s.after(s.c.tim.CapWait, func() error {
		// Once CAP LS is answered the server is alive; a slow SASL login
		// is then not this timer's business.
		if s.reg.sentNick || s.reg.capAnswer {
			return nil
		}
		if s.saslWanted() {
			return s.later("no answer to the capability request, so SASL cannot run")
		}
		return s.sendNickUser()
	})
	return nil
}

func (s *session) sendNickUser() error {
	if s.reg.sentNick {
		return nil
	}
	s.reg.sentNick = true
	cfg := s.c.cfg
	if err := s.w.send("NICK", s.tryNick); err != nil {
		return err
	}
	return s.w.sendTrailing("USER", cfg.User, "0", "*", cfg.RealName)
}

func (s *session) endCaps() error {
	if err := s.w.send("CAP", "END"); err != nil {
		return err
	}
	return s.sendNickUser()
}

func (s *session) handleRegistration(l Line) error {
	switch l.Command {
	case "CAP":
		return s.handleCap(l)
	case "421":
		if len(l.Params) > 1 && strings.EqualFold(l.Params[1], "CAP") {
			if s.saslWanted() {
				return s.later("server has no capability support, so SASL cannot run")
			}
			return s.sendNickUser()
		}
	case "AUTHENTICATE":
		if len(l.Params) > 0 && l.Params[0] == "+" && s.reg.saslSent {
			return s.sendSASLPayload()
		}
	case "903":
		// A replayed 903 after the welcome, or one we never asked for,
		// must not send CAP END again.
		if s.reg.registered || !s.reg.saslSent {
			return nil
		}
		s.reg.saslDone = true
		return s.endCaps()
	case "904", "905", "906", "907":
		if s.reg.registered {
			return nil
		}
		// Only 904 says the account or password was refused, and not when
		// the server says its services are away.
		if l.Command == "904" && !containsAny(strings.ToLower(lastParam(l)), "temporar", "unavailable", "try again") {
			return fatalf("SASL login failed (%s): %s", l.Command, lastParam(l))
		}
		return s.later("SASL login failed (%s): %s", l.Command, lastParam(l))
	}
	return nil
}

func (s *session) handleCap(l Line) error {
	if len(l.Params) < 3 {
		return nil
	}
	switch strings.ToUpper(l.Params[1]) {
	case "LS":
		if s.reg.registered || s.reg.capAnswer {
			return nil // a capability list is only meaningful during login
		}
		more := l.Params[2] == "*" && len(l.Params) > 3
		list := l.Params[len(l.Params)-1]
		for _, item := range strings.Fields(list) {
			name, val, _ := strings.Cut(item, "=")
			name = strings.ToLower(name)
			// The list is bounded; only the one capability we use is
			// always kept.
			if len(s.reg.capLS) < maxCaps || name == "sasl" {
				s.reg.capLS[name] = val
			}
		}
		if more {
			return nil
		}
		s.reg.capAnswer = true
		return s.capsListed()
	case "ACK":
		if s.saslWanted() && hasWord(l.Params[len(l.Params)-1], "sasl") && !s.reg.saslSent {
			s.reg.saslSent = true
			return s.w.send("AUTHENTICATE", "PLAIN")
		}
	case "NAK":
		if s.saslWanted() {
			return s.later("server refused the sasl capability")
		}
	}
	return nil
}

func hasWord(list, word string) bool {
	for _, f := range strings.Fields(list) {
		if strings.EqualFold(f, word) {
			return true
		}
	}
	return false
}

func (s *session) capsListed() error {
	if !s.saslWanted() {
		return s.endCaps()
	}
	mechs, ok := s.reg.capLS["sasl"]
	if !ok {
		return s.later("server does not offer SASL")
	}
	if mechs != "" && !hasWord(strings.ReplaceAll(mechs, ",", " "), "PLAIN") {
		return s.later("server offers SASL but not PLAIN")
	}
	return s.w.sendTrailing("CAP", "REQ", "sasl")
}

// sendSASLPayload sends "\0account\0password" in pieces of at most 400
// bytes. A payload that is an exact multiple of 400 ends with an empty
// piece, written as "+", so the server knows it is complete.
func (s *session) sendSASLPayload() error {
	sa := s.c.cfg.SASL
	enc := base64.StdEncoding.EncodeToString([]byte("\x00" + sa.Account + "\x00" + sa.Password))
	for len(enc) >= saslChunk {
		if err := s.w.send("AUTHENTICATE", enc[:saslChunk]); err != nil {
			return err
		}
		enc = enc[saslChunk:]
	}
	if enc == "" {
		enc = "+"
	}
	return s.w.send("AUTHENTICATE", enc)
}
