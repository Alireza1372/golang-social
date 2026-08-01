package main

import (
	"net/http"
)

// HealthCheck godoc
//
//	@Summary		Check Health
//	@Description	Check Health of api
//	@Tags			ops
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	string	"Status is ok"
//	@Failure		500	{object}	error
//	@Security		ApiKeyAuth
//	@Router			/health [get]
func (app *application) healthCheckHandler(w http.ResponseWriter, r *http.Request) {

	data := map[string]string{
		"status":  "Ok",
		"env":     app.config.env,
		"version": version,
	}

	err := app.jsonResponse(w, http.StatusOK, data)

	if err != nil {
		app.internalServerErrorResponse(w, r, err)
		return
	}

}
