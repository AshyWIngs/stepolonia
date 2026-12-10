package adminhttp

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
)

const (
	contentDraftTag        = "content-drafts"
	contentDraftSchema     = "SavedContentDraft"
	readableDraftSchema    = "ReadableContentDraft"
	draftSharedField       = "shared"
	draftLocalesField      = "locales"
	typeIDField            = "type_id"
	draftVersionField      = "version"
	publicationIDField     = "publication_id"
	draftValuesField       = "values"
	localSequenceField     = "local_seq"
	sharedSequenceField    = "shared_seq"
	draftExampleField      = "headline"
	draftRelationFieldID   = "field_id"
	draftRelationTargetID  = "target_item_id"
	currentDraftVersionDoc = "Current item version."
)

const draftRelationListsField = "relation_lists"

type draftReceipt struct {
	ItemID   string `json:"item_id"`
	TypeID   string `json:"type_id"`
	SchemaNo int64  `json:"schema_no,string"`
	Version  int64  `json:"version,string"`
}

type savedDraftResponse struct {
	draftReceipt
	PublicationID string `json:"publication_id,omitempty"`
	*readableDraft
}

type readableDraft struct {
	RelationLists  []content.RelationList         `json:"relation_lists"`
	Shared         content.ScalarValues           `json:"shared"`
	SharedSeq      int64                          `json:"shared_seq,string"`
	SharedReadySeq *string                        `json:"shared_ready_seq"`
	Locales        map[string]readableDraftLocale `json:"locales"`
	Relations      []readableDraftRelation        `json:"relations"`
}

type readableDraftLocale struct {
	Values   content.ScalarValues `json:"values"`
	LocalSeq int64                `json:"local_seq,string"`
	Ready    *draftReady          `json:"ready"`
}

type draftReady struct {
	LocalSeq         int64 `json:"local_seq,string"`
	SharedSeq        int64 `json:"shared_seq,string"`
	SchemaNo         int64 `json:"schema_no,string"`
	LocaleGeneration int64 `json:"locale_generation,string"`
}

type readableDraftRelation struct {
	FieldID      string `json:"field_id"`
	Locale       string `json:"locale"`
	TargetTypeID string `json:"target_type_id"`
	TargetItemID string `json:"target_item_id"`
}

func newDraftReceipt(state content.DraftState) draftReceipt {
	return draftReceipt{ItemID: state.ItemID, TypeID: state.TypeID, SchemaNo: state.SchemaNo, Version: state.Version}
}

func draftResponse(state content.DraftState) savedDraftResponse {
	out := savedDraftResponse{draftReceipt: newDraftReceipt(state), PublicationID: state.PublicationID}
	// A positive shared sequence identifies a readable projection. The service
	// returns the identity and version only when the actor lacks item read access.
	if state.SharedSeq == 0 {
		return out
	}
	projection := &readableDraft{
		Shared: nonnullScalarValues(state.Shared), SharedSeq: state.SharedSeq,
		Locales: make(map[string]readableDraftLocale, len(state.Locales)), Relations: []readableDraftRelation{}, RelationLists: []content.RelationList{},
	}
	if state.SharedReadySeq.Valid {
		seq := strconv.FormatInt(state.SharedReadySeq.Int64, 10)
		projection.SharedReadySeq = &seq
	}
	for locale, draft := range state.Locales {
		projection.Locales[locale] = readableDraftLocale{Values: nonnullScalarValues(draft.Values), LocalSeq: draft.LocalSeq, Ready: (*draftReady)(draft.Ready)}
	}
	for _, relation := range state.Relations {
		if relation.Position == 0 {
			projection.Relations = append(projection.Relations, readableDraftRelation{FieldID: relation.FieldID, Locale: relation.Locale, TargetTypeID: relation.TargetTypeID, TargetItemID: relation.TargetItemID})
			continue
		}
		n := len(projection.RelationLists)
		if n == 0 || projection.RelationLists[n-1].FieldID != relation.FieldID || projection.RelationLists[n-1].Locale != relation.Locale {
			projection.RelationLists = append(projection.RelationLists, content.RelationList{FieldID: relation.FieldID, Locale: relation.Locale})
			n++
		}
		projection.RelationLists[n-1].ItemIDs = append(projection.RelationLists[n-1].ItemIDs, relation.TargetItemID)
	}
	out.readableDraft = projection
	return out
}

func nonnullScalarValues(values content.ScalarValues) content.ScalarValues {
	if values == nil {
		return content.ScalarValues{}
	}
	return values
}

func draftRequestExample() saveDraftInput {
	return saveDraftInput{ExpectedVersion: 2, SchemaNo: 1, Locales: map[string]draftLocalePatch{
		"en": {Values: map[string]content.FieldValue{draftExampleField: {Kind: "string", Value: json.RawMessage(`"Spring workshops"`)}}},
	}}
}

var draftRequestContract = draftRequestSchema()

func draftRequestSchema() *huma.Schema {
	key := stringSchema("Stable field key from the item's pinned collection schema.")
	key.Pattern = contentKeyPattern
	unset := &huma.Schema{Type: huma.TypeArray, Items: key, UniqueItems: true, Description: "Field keys removed explicitly. Omitted changes preserve existing values."}
	kind := stringSchema("Scalar kind in the pinned schema. The value uses the codec for that kind.")
	kind.Enum = stringValues([]string{"string", "text", "markdown", "image", "integer", "decimal", "datetime", "enum", "boolean"})
	field := closedObjectSchema("One typed scalar set. Boolean uses a JSON boolean. Other kinds use strings, including exact numeric values.",
		map[string]*huma.Schema{"kind": kind, "value": draftScalarSchema()}, []string{"kind", "value"}, nil)
	shared := draftValueMap("Scalar changes indexed by stable shared field key.", field)
	values := draftValueMap("Scalar changes indexed by stable localized field key.", field)
	locale := closedObjectSchema("Changes to a single locale.", map[string]*huma.Schema{draftValuesField: values, "unset": unset}, nil, nil)
	relation := relationPatchSchema()
	schema := closedObjectSchema("Versioned patch checked against the pinned schema. Omitted fields and relation slots remain unchanged.", map[string]*huma.Schema{
		expectedVersionField: contentVersionSchema(currentDraftVersionDoc, "2"),
		schemaNoField:        contentVersionSchema("Semantic schema pinned to the draft.", "1"),
		draftSharedField:     shared, "unset_shared": unset,
		draftLocalesField:        draftValueMap("Localized changes indexed by normalized language code.", locale),
		presentationVariantField: {Type: huma.TypeString, MaxLength: new(content.MaxCollectionNameLength), Description: "Published detail presentation of this collection. An empty string selects its standard layout. This shared change invalidates translation readiness."},
		anonymousByLocaleField:   anonymitySchema("The draft creator may save an anonymity choice for a translation before moderation."),
		draftRelationListsField:  {Type: huma.TypeArray, Items: relationListSchema(), MaxItems: new(64), Description: "Replace the selected ordered lists. Omit a list to preserve it."},
		"relation_changes":       {Type: huma.TypeArray, Items: relation, MaxItems: new(64), Description: "Update distinct field and locale slots. Omit target_item_id to remove the relation in that slot."},
	}, []string{expectedVersionField, schemaNoField}, draftRequestExample())
	// Huma precomputes regular properties but does not traverse map values.
	field.PrecomputeMessages()
	locale.PrecomputeMessages()
	schema.PrecomputeMessages()
	return schema
}

func relationPatchSchema() *huma.Schema {
	target := uuidSchema(exampleUUID)
	target.Description = "A readable target item of the collection defined by the field. Omit to remove the relation."
	field := uuidSchema(exampleUUID)
	field.Description = "Stable relation field ID that the actor can update."
	locale := stringSchema("Omit for a shared relation. Use the normalized code of a saved draft locale for a localized relation.", "pl")
	locale.Pattern = "^[a-z0-9]+(-[a-z0-9]+)*$"
	locale.MaxLength = new(64)
	return closedObjectSchema("Change one relation field and locale slot.", map[string]*huma.Schema{
		draftRelationFieldID: field, draftRelationTargetID: target, candidateLocaleField: locale,
	}, []string{draftRelationFieldID}, nil)
}

func relationListSchema() *huma.Schema {
	slot := relationPatchSchema()
	delete(slot.Properties, draftRelationTargetID)
	slot.Properties["item_ids"] = &huma.Schema{Type: huma.TypeArray, Items: uuidSchema(exampleUUID), UniqueItems: true, MaxItems: new(content.MaxRelationListItems), Description: "Items with a readable title from the field’s target collection in display order. An empty array clears this selection."}
	slot.Required = append(slot.Required, "item_ids")
	slot.Description = "An ordered selection for one field and language."
	return slot
}

func draftScalarSchema() *huma.Schema {
	return &huma.Schema{AnyOf: []*huma.Schema{{Type: huma.TypeString}, {Type: huma.TypeBoolean}}}
}

func draftValueMap(description string, value *huma.Schema) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, AdditionalProperties: value, Description: description}
}

func draftResultSchema() *huma.Schema {
	ready := closedObjectSchema("Exact approved readiness tuple for this locale.", map[string]*huma.Schema{
		localSequenceField:  contentVersionSchema("Approved locale sequence.", "2"),
		sharedSequenceField: contentVersionSchema("Approved shared sequence.", "1"),
		schemaNoField:       contentVersionSchema("Approved semantic schema.", "1"),
		"locale_generation": contentVersionSchema("Approved language generation.", "1"),
	}, []string{localSequenceField, sharedSequenceField, schemaNoField, "locale_generation"}, nil)
	ready.Nullable = true
	locale := closedObjectSchema("Actor-readable scalar values and locale readiness.", map[string]*huma.Schema{
		draftValuesField:   draftValueMap("Actor-readable scalar values.", draftScalarSchema()),
		localSequenceField: contentVersionSchema("Current locale sequence.", "2"),
		"ready":            ready,
	}, []string{draftValuesField, localSequenceField, "ready"}, nil)
	relation := closedObjectSchema("One actor-readable relation whose target is also readable.", map[string]*huma.Schema{
		draftRelationFieldID: uuidSchema(exampleUUID), candidateLocaleField: stringSchema("Language code for a localized relation or empty for a shared relation.", "en"),
		"target_type_id": uuidSchema(exampleUUID), draftRelationTargetID: uuidSchema(exampleUUID),
	}, []string{draftRelationFieldID, candidateLocaleField, "target_type_id", draftRelationTargetID}, nil)
	readySeq := contentVersionSchema("Approved shared sequence or null until approved.", "1")
	readySeq.Nullable = true
	example := savedDraftResponse{draftReceipt: draftReceipt{ItemID: exampleUUID, TypeID: exampleUUID, SchemaNo: 1, Version: 3}, readableDraft: &readableDraft{
		Shared: content.ScalarValues{}, SharedSeq: 1, Relations: []readableDraftRelation{}, RelationLists: []content.RelationList{},
		Locales: map[string]readableDraftLocale{"en": {Values: content.ScalarValues{draftExampleField: json.RawMessage(`"Spring workshops"`)}, LocalSeq: 2}},
	}}
	schema := closedObjectSchema("Committed draft identity and version. Readable draft state is included only for actors with item read access.", map[string]*huma.Schema{
		itemIDField: uuidSchema(exampleUUID), typeIDField: uuidSchema(exampleUUID),
		schemaNoField:       contentVersionSchema("Semantic schema pinned to the draft.", "1"),
		draftVersionField:   contentVersionSchema("Committed item version; use it for the next edit.", "3"),
		draftSharedField:    draftValueMap("Actor-readable shared field values.", draftScalarSchema()),
		sharedSequenceField: contentVersionSchema("Current shared sequence.", "1"), "shared_ready_seq": readySeq,
		draftLocalesField:       draftValueMap("Actor-readable localized drafts indexed by language code.", locale),
		draftRelationListsField: {Type: huma.TypeArray, Items: relationListSchema()},
		"relations":             {Type: huma.TypeArray, Items: relation},
		publicationIDField:      uuidSchema(exampleUUID),
	}, []string{itemIDField, typeIDField, schemaNoField, draftVersionField}, example)
	schema.Examples = append(schema.Examples, example.draftReceipt)
	return schema
}

func createDraftRequestBody(registry huma.Registry) *huma.RequestBody {
	name := createDraftOperation + "Request"
	example := map[string]string{schemaNoField: "1"}
	registry.Map()[name] = closedObjectSchema("Schema revision to pin to the empty draft.", map[string]*huma.Schema{
		schemaNoField: contentVersionSchema("Current collection schema checked under the shared security mutex.", "1"),
	}, []string{schemaNoField}, example)
	return &huma.RequestBody{
		Required: true, Description: "One JSON object, at most 4096 bytes. Provide only schema_no as a canonical positive int64 string. Duplicate or unknown properties, null and trailing JSON are rejected.",
		Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: example}},
	}
}

func createdDraftResultSchema() *huma.Schema {
	return closedObjectSchema("Identity and initial version of a committed empty draft.", map[string]*huma.Schema{
		itemIDField: uuidSchema(exampleUUID), typeIDField: uuidSchema(exampleUUID),
		schemaNoField:     contentVersionSchema("Current collection schema pinned to the new draft.", "1"),
		draftVersionField: contentVersionSchema("Initial item version; use it for the first edit.", "1"),
	}, []string{itemIDField, typeIDField, schemaNoField, draftVersionField},
		draftReceipt{ItemID: exampleUUID, TypeID: exampleUUID, SchemaNo: 1, Version: 1})
}

func draftErrorCodes(rt route) map[int][]string {
	if conflicts, ok := draftCandidateConflicts[rt.operationID]; ok {
		codes := draftErrorCodes(saveDraftRoute)
		codes[http.StatusConflict] = conflicts
		if rt.operationID == publishOperation {
			codes[http.StatusBadRequest] = append(codes[http.StatusBadRequest], invalidImageReferenceCode)
		}
		return codes
	}
	if rt.operationID == createDraftOperation {
		return map[int][]string{
			400: {validationCode}, 401: {authenticationCode}, 403: {originCode, csrfCode},
			404: {notFoundCode}, 405: {methodNotAllowedCode}, 409: {schemaConflictCode},
			413: {bodyTooLargeCode}, 429: {rateLimitedCode}, 503: {securityUnavailableCode},
		}
	}
	if rt.method == http.MethodGet {
		return map[int][]string{
			400: {validationCode}, 401: {authenticationCode}, 403: {originCode}, 404: {notFoundCode},
			405: {methodNotAllowedCode}, 503: {securityUnavailableCode},
		}
	}
	codes := map[int][]string{
		400: {validationCode}, 401: {authenticationCode}, 403: {originCode, csrfCode, permissionCode},
		404: {notFoundCode}, 405: {methodNotAllowedCode}, 409: {versionConflictCode, schemaConflictCode},
		413: {bodyTooLargeCode}, 429: {rateLimitedCode}, 503: {securityUnavailableCode},
	}
	if rt.operationID == changeHomeOperation {
		codes[http.StatusConflict] = []string{versionConflictCode}
	}
	if rt.operationID == saveDraftOperation {
		codes[http.StatusConflict] = append(codes[http.StatusConflict], relationUnavailableCode, localeUnavailableCode)
	}
	return codes
}

func draftReadSchema() *huma.Schema {
	schema := draftResultSchema()
	schema.Description = "The current draft identity, version and actor-readable projection."
	schema.Required = append(schema.Required, draftSharedField, sharedSequenceField, "shared_ready_seq", draftLocalesField, "relations", draftRelationListsField)
	schema.Examples = schema.Examples[:1]
	return schema
}

func draftSuccessDescription(operationID string) string {
	switch operationID {
	case changeHomeOperation:
		return "Returns the committed homepage assignment version."
	case readPortalHomeOperation:
		return "Returns the UUID of the designated homepage item."
	case portalHomeCandidatesOperation:
		return "Returns eligible published materials in the requested section and language."
	case listCollectionsOperation:
		return "Returns a bounded page of collections within the actor's read grants."
	case readDraftMetadataOperation:
		return "Returns only the actor-readable field definitions for the current draft."
	case adoptSchemaOperation:
		return "Returns the adopted schema and updated draft version after removing retired draft values and relations."
	case unpublishOperation:
		return "Returns the updated draft version after removing the public pointer and clearing readiness."
	case restorePublicationOperation:
		return "Returns the latest sealed publication ID after restoring visibility and recording the audit. Draft values and readiness are preserved."
	case discardDraftOperation:
		return "The never-published draft has been discarded and its audit has committed."
	case listDraftsOperation:
		return "Returns a bounded page of draft identities and versions authorized by collection and item scope."
	case createDraftOperation:
		return "Item, empty draft, creator assignment and audit committed. Returns the new item and collection IDs and the draft version."
	case readySharedOperation, readyLocaleOperation:
		return "Readiness and audit committed. Returns the current item version and any actor-readable draft state."
	case publishOperation:
		return "Publication and audit committed. Returns the current item version, the new publication ID and any actor-readable draft state."
	case readDraftOperation:
		return "Returns the current draft version and actor-readable state."
	default:
		return "Draft and audit committed. Returns the current item version and any actor-readable draft state."
	}
}
