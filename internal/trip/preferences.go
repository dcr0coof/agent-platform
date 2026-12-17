package trip

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

// Preferences are a manually maintained template. Reading a session or
// starting a run never merges this template into confirmed constraints.
type preferenceTemplate struct {
	Preferences string `json:"preferences"`
	Version     string `json:"version"`
}

func (h *HTTP) getPreferences(w http.ResponseWriter, r *http.Request) {
	var saved preferenceTemplate
	err := h.Service.Store.db.QueryRow("SELECT preferences,version FROM travel_preferences WHERE owner=?", owner(r)).Scan(&saved.Preferences, &saved.Version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, saved)
}

func (h *HTTP) putPreferences(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Preferences *string `json:"preferences"`
		Version     *string `json:"version"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Preferences == nil || input.Version == nil {
		problem(w, 400, "请同时提交偏好和版本")
		return
	}
	next := preferenceTemplate{Preferences: strings.TrimSpace(*input.Preferences)}
	if err := (Constraints{Preferences: next.Preferences}).Validate(); err != nil {
		problem(w, 400, err.Error())
		return
	}
	db := h.Service.Store.db
	var res sql.Result
	var err error
	switch {
	case next.Preferences == "":
		res, err = db.Exec("DELETE FROM travel_preferences WHERE owner=? AND version=?", owner(r), *input.Version)
	case *input.Version == "":
		next.Version = newID()
		res, err = db.Exec("INSERT INTO travel_preferences(owner,preferences,version) VALUES(?,?,?) ON CONFLICT(owner) DO NOTHING", owner(r), next.Preferences, next.Version)
	default:
		next.Version = newID()
		res, err = db.Exec("UPDATE travel_preferences SET preferences=?,version=? WHERE owner=? AND version=?", next.Preferences, next.Version, owner(r), *input.Version)
	}
	if err != nil {
		fail(w, err)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		fail(w, err)
		return
	}
	if n != 1 {
		problem(w, 409, "常用偏好已变更，请重新读取后再操作")
		return
	}
	respond(w, http.StatusOK, next)
}
