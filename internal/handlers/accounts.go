package handlers

import (
	"net/http"

	"github.com/sammcj/up/internal/api"
	"github.com/sammcj/up/templates"
)

type AccountsHandler struct {
	auth *AuthHandler
}

func NewAccountsHandler(auth *AuthHandler) *AccountsHandler {
	return &AccountsHandler{auth: auth}
}

func (h *AccountsHandler) List(w http.ResponseWriter, r *http.Request) {
	token, err := h.auth.GetToken(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	filterType := r.URL.Query().Get("type")
	filterOwnership := r.URL.Query().Get("ownership")

	client := api.NewClient(token)
	resp, err := client.ListAccounts(filterType, filterOwnership)
	if err != nil {
		http.Error(w, "Failed to fetch accounts: "+err.Error(), http.StatusInternalServerError)
		return
	}

	render(w, r, templates.Accounts(resp.Data, filterType, filterOwnership))
}
