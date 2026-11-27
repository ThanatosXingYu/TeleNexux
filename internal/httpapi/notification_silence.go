package httpapi

import (
	"errors"
	"net/http"

	"github.com/ThanatosXingYu/TeleNexux/internal/operations"
)

func (a *API) changeNotificationSilence(w http.ResponseWriter, r *http.Request) {
	if !a.prepareOperations(w) {
		return
	}
	var input struct {
		Minutes int `json:"minutes"`
	}
	if r.Method == http.MethodPut {
		if !prepareJSONMutation(w, r) || !decodeJSONBody(w, r, &input) {
			return
		}
		if input.Minutes < 1 || input.Minutes > 1440 {
			writeError(w, http.StatusUnprocessableEntity, "invalid_silence", "请选择 1 到 1440 分钟的静默时长")
			return
		}
	}
	silence, err := a.operations.SetNotificationSilence(r.Context(), input.Minutes, currentActor(r))
	switch {
	case errors.Is(err, operations.ErrInvalidNotificationSilence):
		writeError(w, http.StatusUnprocessableEntity, "invalid_silence", "静默设置无效")
	case err != nil:
		a.logger.Error("change notification silence", "error", err)
		writeError(w, http.StatusInternalServerError, "silence_update_failed", "无法更新外部投递静默状态")
	default:
		writeJSON(w, http.StatusOK, silence)
	}
}
