package auth

import "github.com/go-chi/chi/v5"

// Routes mounts /auth/* on the root router.
func (s *Service) Routes(r chi.Router) {
	r.Post("/auth/login", s.login)
	r.Post("/auth/callback", s.callback)
	r.With(s.RequireSession).Post("/auth/logout", s.logout)
	r.With(s.RequireSession).Get("/auth/session", s.session)
}
