package rest

import (
	"amg-ecommerce/backend/pkg/identity/user"
	"net/http"
)

func (s *Server) operationalSettings(w http.ResponseWriter, _ *http.Request, _ user.User) {
	respond(w, http.StatusOK, map[string]any{
		"paymentMethod":  "cod",
		"currency":       "PHP",
		"returnWindow":   s.returnWindow.String(),
		"returnsEnabled": s.returnWindow > 0,
	})
}
