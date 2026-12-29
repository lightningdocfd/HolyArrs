package accounts

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// The requests address is an optional second listen address for people who
// only ask for titles (HOLYARRS_REQUESTS_ADDR). It serves the same app, but
// everyone there counts as a member, whatever they are on the main address,
// so RoutePerms decides what is open: a new page for members works there at
// once, and a new page for admins never does.
type requestsAddressKey struct{}

// OnRequestsAddress serves h as the requests address. The mark is on the
// request's context, so nothing a visitor sends can add or remove it.
func OnRequestsAddress(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestsAddressKey{}, true)))
	})
}

func onRequestsAddress(ctx context.Context) bool {
	on, _ := ctx.Value(requestsAddressKey{}).(bool)
	return on
}

// offRequestsAddress are the routes that need no sign-in, or bring a key of
// their own, and are not for people who only ask: first-run setup, the owner
// reset, a browser add-on's hand-off, plugins, other apps and AI apps. An
// approved AI action runs with that app's rights, so approving is off too.
func offRequestsAddress(r *http.Request) bool {
	p := r.URL.Path
	return setupRoute(r) || strings.HasPrefix(p, "/api/v1/auth/owner-reset/") || p == "/api/v1/sources/handoff" ||
		pluginBearer(r) != "" || ArrSide(p) != "" || mcpPath(p) || aiPublic(r) || p == "/api/v1/auth/ai-connect" ||
		p == "/api/v1/ai/approvals" || strings.HasPrefix(p, "/api/v1/ai/approvals/") || p == "/metrics"
}

// ownAsks are the permissions about a person's own requests, the only ones
// that count on the requests address.
var ownAsks = []webserver.Perm{webserver.PermAsk, webserver.PermAskFourK, webserver.PermAutoApprove, webserver.PermAutoApproveShows, webserver.PermAutoApproveFourK}

// hereAs is who the signed-in person is at the address they came in by: on
// the requests address a member who keeps only their own requests' permissions.
func hereAs(ctx context.Context, who webserver.Caller) webserver.Caller {
	if !onRequestsAddress(ctx) {
		return who
	}
	all := who.Effective()
	who.Perms = slices.DeleteFunc(slices.Clone(all), func(p webserver.Perm) bool { return !slices.Contains(ownAsks, p) })
	who.LessHere = who.Role != webserver.RoleMember || len(who.Perms) < len(all)
	who.OwnerHere = who.IsOwner()
	who.Role = webserver.RoleMember
	return who
}

// asHere hands next the person as hereAs sees them.
func asHere(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if who, ok := webserver.From(r.Context()); ok && onRequestsAddress(r.Context()) {
			r = r.WithContext(webserver.ContextWith(r.Context(), hereAs(r.Context(), who)))
		}
		next.ServeHTTP(w, r)
	})
}
