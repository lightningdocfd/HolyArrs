package accounts

import "github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"

// The IRC networks, channels and rules follow Sources: reading them is
// Library work and open to a read key (no view holds a password), changing
// them is Settings.
func init() {
	for r, p := range map[string]webserver.Perm{
		"GET /api/v1/irc/presets":                                webserver.PermManageLibrary,
		"POST /api/v1/irc/presets/{id}/setup":                    webserver.PermSettings,
		"GET /api/v1/irc/networks":                               webserver.PermManageLibrary,
		"GET /api/v1/irc/networks/{id}":                          webserver.PermManageLibrary,
		"GET /api/v1/irc/networks/{id}/status":                   webserver.PermManageLibrary,
		"GET /api/v1/irc/networks/{id}/rules":                    webserver.PermManageLibrary,
		"GET /api/v1/irc/networks/{id}/rules/{rule_id}":          webserver.PermManageLibrary,
		"GET /api/v1/irc/networks/{id}/channels/{channel_id}/log":                      webserver.PermSettings,
		"POST /api/v1/irc/networks":                              webserver.PermSettings,
		"PUT /api/v1/irc/networks/{id}":                          webserver.PermSettings,
		"DELETE /api/v1/irc/networks/{id}":                       webserver.PermSettings,
		"POST /api/v1/irc/networks/{id}/restart":                 webserver.PermSettings,
		"POST /api/v1/irc/networks/{id}/channels":                webserver.PermSettings,
		"PUT /api/v1/irc/networks/{id}/channels/{channel_id}":    webserver.PermSettings,
		"DELETE /api/v1/irc/networks/{id}/channels/{channel_id}": webserver.PermSettings,
		"POST /api/v1/irc/networks/{id}/rules":                   webserver.PermSettings,
		"PUT /api/v1/irc/networks/{id}/rules/{rule_id}":          webserver.PermSettings,
		"DELETE /api/v1/irc/networks/{id}/rules/{rule_id}":       webserver.PermSettings,
	} {
		RoutePerms[r] = p
		// The log holds channel text, so a read key does not open it.
		switch {
		case r[:3] != "GET":
		case p == webserver.PermSettings:
			RouteScopes[r] = webserver.ScopeAdmin
		default:
			ReadRoutes[r] = true
		}
	}
}
