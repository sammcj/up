package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/sammcj/up/internal/cache"
	"github.com/sammcj/up/internal/handlers"
	"github.com/sammcj/up/internal/session"
)

func main() {
	port := flag.String("port", "8080", "Server port")
	secure := flag.Bool("secure", false, "Use secure cookies (requires HTTPS)")
	flag.Parse()

	if envPort := os.Getenv("PORT"); envPort != "" {
		*port = envPort
	}

	sessionMgr, err := session.NewManager(nil, *secure)
	if err != nil {
		log.Fatalf("Failed to create session manager: %v", err)
	}

	txCache := cache.New()

	authHandler := handlers.NewAuthHandler(sessionMgr)
	accountsHandler := handlers.NewAccountsHandler(authHandler)
	transactionsHandler := handlers.NewTransactionsHandler(authHandler)
	twoUpHandler := handlers.NewTwoUpHandler(authHandler, txCache)

	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		if sessionMgr.HasToken(r) {
			http.Redirect(w, r, "/accounts", http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		}
	})

	r.Get("/login", authHandler.LoginPage)
	r.Post("/login", authHandler.Login)
	r.Post("/logout", authHandler.Logout)

	r.Group(func(r chi.Router) {
		r.Use(authHandler.RequireAuth)

		r.Get("/accounts", accountsHandler.List)
		r.Get("/accounts/{id}/transactions", transactionsHandler.ListByAccount)
		r.Get("/transactions", transactionsHandler.List)
		r.Get("/twoup", twoUpHandler.Tools)
		r.Get("/api/twoup/transactions", twoUpHandler.TransactionsAPI)
	})

	log.Printf("Starting server on :%s", *port)
	log.Printf("Open http://localhost:%s in your browser", *port)

	if err := http.ListenAndServe(":"+*port, r); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
