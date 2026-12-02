package adminhttp

import "net/http"

const (
	portalHomePath           = "/api/v1/admin/portal-home"
	readPortalHomeOperation  = "contentGetPortalHome"
	portalHomeResponseSchema = "PortalHomeBinding"
)

type portalHomeResponse struct {
	ItemID string `json:"item_id" format:"uuid" doc:"UUID of the designated homepage item within the actor's read scope."`
}

var readPortalHomeRoute = route{
	kind: fullKind, method: http.MethodGet, operationID: readPortalHomeOperation,
	summary: "Read the designated homepage item", response: portalHomeResponseSchema,
	description: "Returns the UUID of the installation's designated homepage item. Requires a verified draft database login, a full session and current read access to the item in the portal_home collection. Send no query parameters or body.",
}

func (h *handler) servePortalHome(w http.ResponseWriter, r *http.Request, ip string) {
	req, ok := draftReadRequest(w, r, ip)
	if !ok {
		return
	}
	itemID, err := h.draftEditor.ReadPortalHome(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, portalHomeResponse{ItemID: itemID})
}
