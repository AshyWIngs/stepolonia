package adminhttp

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const changeHomeOperation = "contentChangePortalHome"
const homeAssignedField = "assigned"
const homeAssignmentSchema = "MaterialHomeAssignment"

var changeHomeRoute = route{
	kind: fullKind, method: http.MethodPut, operationID: changeHomeOperation,
	summary: "Assign or clear the installation homepage from a material", response: homeAssignmentSchema,
	description: "Requires a full session, CSRF, settings.manage and scoped read access to the material. Reads the homepage version supplied with the material metadata. Assigning requires a current publication in an enabled language and collection. Clearing requires the currently assigned item.",
}

type changeHomeInput struct {
	ItemID          string `json:"item_id"`
	Assigned        bool   `json:"assigned"`
	ExpectedVersion int64  `json:"expected_version,string"`
}

var changeHomeSchema = func() *huma.Schema {
	schema := closedObjectSchema("Change the homepage pointer at its independent version.", map[string]*huma.Schema{
		itemIDField: uuidSchema(exampleUUID), homeAssignedField: {Type: huma.TypeBoolean}, expectedVersionField: contentVersionSchema("Current homepage assignment version.", "1"),
	}, []string{itemIDField, homeAssignedField, expectedVersionField}, changeHomeInput{ItemID: exampleUUID, Assigned: true, ExpectedVersion: 1})
	schema.PrecomputeMessages()
	return schema
}()

func homeAssignmentResponse() *huma.Schema {
	return closedObjectSchema("Homepage designation for the current material.", map[string]*huma.Schema{
		draftVersionField: contentVersionSchema("Current homepage assignment version.", "2"),
		homeAssignedField: {Type: huma.TypeBoolean}, "titles": {Type: huma.TypeObject, AdditionalProperties: stringSchema("Readable published title of this material in this language.")},
		"previous_titles": {Type: huma.TypeObject, AdditionalProperties: stringSchema("Readable previous material title in this language.")},
	}, []string{draftVersionField, homeAssignedField}, content.HomeAssignment{Version: 2, Assigned: true})
}

func (h *handler) changeHomeAssignment(w http.ResponseWriter, r *http.Request, rt route, ip string) {
	req, ok := replacementRequest(w, r, rt, ip)
	if !ok {
		return
	}
	raw, code, status := readJSONBody(w, r, maxCredentialBodyBytes)
	if code != "" {
		problem(w, status, code)
		return
	}
	var input changeHomeInput
	if !decodeClosedCommand(raw, changeHomeSchema, &input) {
		writeError(w, identity.ErrValidation)
		return
	}
	receipt, err := h.draftEditor.ChangeHomeAssignment(r.Context(), req, input.ItemID, input.Assigned, input.ExpectedVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, receipt)
}
