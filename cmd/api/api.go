package main

import (
	"context"
	"errors"
	"expvar"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Alireza1372/social/docs"
	"github.com/Alireza1372/social/internal/auth"
	"github.com/Alireza1372/social/internal/mailer"
	"github.com/Alireza1372/social/internal/ratelimiter"
	"github.com/Alireza1372/social/internal/store"
	"github.com/Alireza1372/social/internal/store/cache"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	"go.uber.org/zap"
)

const version = "0.0.1"

// for dependencies
type application struct {
	config        config
	store         store.Storage
	logger        *zap.SugaredLogger
	mailer        mailer.Client
	authenticator auth.Authenticator
	cacheStore    cache.Storage
	rateLimiter   ratelimiter.Limiter
}

// for configurations
type config struct {
	addr        string
	db          dbConfig
	env         string
	apiURL      string
	mail        mailConfig
	frontendURL string
	auth        authConfig
	redis       redisConfig
	rateLimiter ratelimiter.Config
}

type redisConfig struct {
	addr      string
	pw        string
	db        int
	isEnabled bool
}

type authConfig struct {
	basic basicAuthenticationConfig
	token tokenAuthenticationConfig
}

type basicAuthenticationConfig struct {
	username string
	password string
}

type tokenAuthenticationConfig struct {
	secret string
	exp    time.Duration
	iss    string
}

type mailConfig struct {
	exp       time.Duration
	fromEmail string
	mailTrap  maiTrapConfig
}

type maiTrapConfig struct {
	apiKey string
}

type dbConfig struct {
	addr         string
	maxOpenConns int
	maxIdleConns int
	maxOpenTime  string
}

func (app *application) mount() http.Handler {
	//this function(method) return *chi.Mux that ultimately is http.Handler

	r := chi.NewRouter()

	r.Use(cors.Handler(cors.Options{
		// AllowedOrigins:   []string{"https://foo.com"}, // Use this to allow specific origin hosts
		AllowedOrigins: []string{"https://*", "http://*", "http://localhost:8080/v1/swagger/*"},
		// AllowOriginFunc:  func(r *http.Request, origin string) bool { return true },
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300, // Maximum value not ignored by any of major browsers
	}))
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(app.RateLimiterMiddleware)

	// /V1/
	r.Route("/v1", func(r chi.Router) {

		// r.With(app.BasicAuthenticationMiddleware).Get("/health", app.healthCheckHandler)
		r.Get("/health", app.healthCheckHandler)
		r.With(app.BasicAuthenticationMiddleware).Get("/debug/var",expvar.Handler().ServeHTTP)

		//for doc swagger version 2
		docsURL := fmt.Sprintf("%s/swagger/doc.json", app.config.addr)
		r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL(docsURL)))

		// /v1/posts
		r.Route("/posts", func(r chi.Router) {
			r.Use(app.AuthenticationTokenMiddleware)
			r.Post("/", app.createPostHandler)

			// /v1/posts/{postID}
			r.Route("/{postID}", func(r chi.Router) {
				r.Use(app.postsContextMiddleware)
				r.Get("/", app.getPostHandler)
				r.Delete("/", app.checkPostOwnership("admin", app.deletePostHandler))

				r.Patch("/", app.checkPostOwnership("moderator", app.updatePostHandler))

			})
		})

		// /v1/users
		r.Route("/users", func(r chi.Router) {

			r.Put("/activate/{token}", app.activateUserHandler)
			// /v1/users/{userID}
			r.Route("/{userID}", func(r chi.Router) {
				r.Use(app.AuthenticationTokenMiddleware)
				// r.Use(app.userContextMiddleware)
				r.Get("/", app.getUserHandler)

				// PUT /v1/users/{userID}/follow
				r.Post("/follow", app.followUserHandler)

				// DELETE or PUT /v1/users/{userID}/unfollow
				r.Post("/unfollow", app.unfollowUserHandler)

			})

			r.Group(func(r chi.Router) {
				r.Use(app.AuthenticationTokenMiddleware)

				r.Get("/feed", app.getUserFeedHandler)
			})
		})
		// /v1/authentication Public routes
		r.Route("/authentication", func(r chi.Router) {
			r.Post("/user", app.registerUserHandler)
			r.Post("/token", app.createTokenHandler)

		})

	})

	return r
}

func (app *application) run(mux http.Handler) error {

	//Docs
	docs.SwaggerInfo.Version = version
	docs.SwaggerInfo.Host = app.config.apiURL
	docs.SwaggerInfo.BasePath = "/v1"

	server := &http.Server{
		Addr:         app.config.addr,
		Handler:      mux,
		WriteTimeout: time.Second * 30,
		ReadTimeout:  time.Second * 10,
		IdleTimeout:  time.Minute,
	}

	shutdown := make(chan error)

	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		s := <-quit

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		app.logger.Infow("signal caught", "signal", s.String())

		shutdown <- server.Shutdown(ctx)

	}()

	err := server.ListenAndServe()

	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	app.logger.Infow("server has started", "addr", app.config.addr, "env", app.config.env)

	err = <-shutdown

	if err != nil {
		return err
	}

	app.logger.Infow("server has stopped", "addr", app.config.addr, "env", app.config.env)
	return nil

}
