package main

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// announceRules gives the service that follows the announce list, or nil
// while IRC announce is off.
func announceRules(ircs *sources.IRCService, rt *sources.IRCRuntime) *sources.IRCService {
	if rt == nil {
		return nil
	}
	return ircs
}

// wireIRC registers the IRC announce runtime while its held-back switch is
// on: one connection per enabled network, told by the service of every
// change. With the switch off nothing is registered, so nothing connects.
func wireIRC(ircs *sources.IRCService, sr *sources.Searcher, reg *jobs.Registry, sourcesOn func() bool, optional func(jobs.Loop)) *sources.IRCRuntime {
	if !startup.FeatureOn(startup.IRCAnnounce) {
		return nil
	}
	rt := &sources.IRCRuntime{Service: ircs, Search: sr, Registry: reg, Enabled: sourcesOn}
	ircs.OnChange = rt.Notify
	optional(rt.Loop())
	return rt
}
