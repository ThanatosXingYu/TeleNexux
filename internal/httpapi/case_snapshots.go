package httpapi

import (
	"net/http"
	"strconv"

	"github.com/ThanatosXingYu/TeleNexux/internal/operations"
)

func (a *API) addCaseSnapshot(w http.ResponseWriter, r *http.Request) {
	if !a.prepareOperations(w) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input operations.CaseSnapshotInput
	if !decodeJSONBody(w, r, &input) {
		return
	}
	sequence, err := a.operations.AddCaseSnapshot(r.Context(), id, input, currentActor(r))
	if err != nil {
		a.writeCaseReferenceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"sequence": sequence})
}

func (a *API) inspectCaseSource(w http.ResponseWriter, r *http.Request) {
	if !a.prepareOperations(w) {
		return
	}
	query := r.URL.Query()
	input := operations.CaseReferenceInput{Kind: query.Get("kind"), Actor: currentActor(r)}
	switch input.Kind {
	case operations.CaseReferenceEvidence:
		input.EvidenceEventID = query.Get("id")
	case operations.CaseReferenceAlert:
		input.AlertID, _ = strconv.ParseInt(query.Get("id"), 10, 64)
	default:
		writeError(w, http.StatusBadRequest, "invalid_source_kind", "请选择证据事件或告警")
		return
	}
	chain, err := a.operations.InspectCaseSource(r.Context(), input)
	if err != nil {
		a.writeCaseReferenceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chain)
}
