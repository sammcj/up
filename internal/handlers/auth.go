package handlers

import (
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/sammcj/up/internal/api"
	"github.com/sammcj/up/internal/session"
	"github.com/sammcj/up/templates"
)

type AuthHandler struct {
	sessions *session.Manager
}

func NewAuthHandler(sessions *session.Manager) *AuthHandler {
	return &AuthHandler{sessions: sessions}
}

func render(w http.ResponseWriter, r *http.Request, component templ.Component) {
	if err := component.Render(r.Context(), w); err != nil {
		log.Printf("Error rendering template: %v", err)
	}
}

func (h *AuthHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	if h.sessions.HasToken(r) {
		http.Redirect(w, r, "/accounts", http.StatusSeeOther)
		return
	}

	render(w, r, templates.Login(""))
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		render(w, r, templates.Login("Invalid form data"))
		return
	}

	token := r.FormValue("token")
	if token == "" {
		w.WriteHeader(http.StatusBadRequest)
		render(w, r, templates.Login("Token is required"))
		return
	}

	client := api.NewClient(token)
	_, err := client.Ping()
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		render(w, r, templates.Login("Invalid token: "+err.Error()))
		return
	}

	if err := h.sessions.SetToken(w, token); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		render(w, r, templates.Login("Failed to create session"))
		return
	}

	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.sessions.ClearToken(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// RequireAuth is middleware that checks for a valid session
func (h *AuthHandler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.sessions.HasToken(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GetToken returns the token from the session, for use by other handlers
func (h *AuthHandler) GetToken(r *http.Request) (string, error) {
	return h.sessions.GetToken(r)
}
