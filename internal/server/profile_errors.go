package server

import (
	"errors"
	"net/http"
	"skillshare/internal/profile"
	"skillshare/internal/profileapply"
	"strings"
)

func writeProfileError(w http.ResponseWriter, err error, params map[string]string) bool {
	code := "profile_refused"
	var refusal *profileapply.Refusal
	if errors.As(err, &refusal) && refusal.Kind != "" {
		code = "profile_" + refusal.Kind
	} else if errors.Is(err, profile.ErrProfileUnavailable) {
		code = "profile_unavailable"
	}
	writeCodedError(w, http.StatusConflict, code, strings.TrimPrefix(err.Error(), "profile switch refused: "), params)
	return true
}
