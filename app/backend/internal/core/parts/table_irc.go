package parts

// The IRC announce routes are core, like the Source routes they sit beside.
func init() {
	for _, r := range []string{
		"GET /api/v1/irc/presets", "POST /api/v1/irc/presets/{id}/setup",
		"GET /api/v1/irc/networks", "POST /api/v1/irc/networks", "GET /api/v1/irc/networks/{id}", "PUT /api/v1/irc/networks/{id}",
		"DELETE /api/v1/irc/networks/{id}", "GET /api/v1/irc/networks/{id}/status", "GET /api/v1/irc/networks/{id}/channels/{channel_id}/log", "POST /api/v1/irc/networks/{id}/restart",
		"POST /api/v1/irc/networks/{id}/channels", "PUT /api/v1/irc/networks/{id}/channels/{channel_id}",
		"DELETE /api/v1/irc/networks/{id}/channels/{channel_id}", "GET /api/v1/irc/networks/{id}/rules",
		"POST /api/v1/irc/networks/{id}/rules", "GET /api/v1/irc/networks/{id}/rules/{rule_id}",
		"PUT /api/v1/irc/networks/{id}/rules/{rule_id}", "DELETE /api/v1/irc/networks/{id}/rules/{rule_id}",
	} {
		routeOwners[r] = Core
	}
}
