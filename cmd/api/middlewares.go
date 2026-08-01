package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"net/http"
	"strconv"

	"github.com/Alireza1372/social/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

type postKeyType string

const postContext postKeyType = "post"

type userKey string

const userContext userKey = "user"

// Fetch a post and put it into the context
func (app *application) postsContextMiddleware(next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		idParam := chi.URLParam(r, "postID")
		postID, err := strconv.ParseInt(idParam, 10, 64)

		if err != nil {
			app.internalServerErrorResponse(w, r, err)
			return
		}

		ctx := r.Context()

		post, err := app.store.Posts.GetByID(ctx, postID)

		if err != nil {
			switch {
			case errors.Is(err, store.ErrorNotFound):
				app.notFoundResponse(w, r, err)
				return
			default:
				app.internalServerErrorResponse(w, r, err)
				return
			}
		}

		ctx = context.WithValue(ctx, postContext, post)
		next.ServeHTTP(w, r.WithContext(ctx))

	})
}

// consume postsContextMiddleware
func getPostFromContext(r *http.Request) *store.Post {
	post, _ := r.Context().Value(postContext).(*store.Post)
	return post
}

// Fetch a post and put it into the context
func (app *application) userContextMiddleware(next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		idParam := chi.URLParam(r, "userID")
		userID, err := strconv.ParseInt(idParam, 10, 64)

		if err != nil {
			app.badRequestResponse(w, r, err)
			return
		}

		ctx := r.Context()
		user, err := app.store.Users.GetByID(ctx, userID)

		if err != nil {
			switch {
			case errors.Is(err, store.ErrorNotFound):
				app.notFoundResponse(w, r, err)
				return
			default:
				app.internalServerErrorResponse(w, r, err)
				return
			}

		}

		ctx = context.WithValue(ctx, userContext, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func getUserFromContext(r *http.Request) *store.User {
	user, _ := r.Context().Value(userContext).(*store.User)
	return user
}

// func (app *application) BasicAuthMiddleware() func(http.Handler) http.Handler {

// 	return func(next http.Handler) http.Handler {

// 		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
// 	}
// }

func (app *application) BasicAuthenticationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// read auth header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			app.unauthorizedBasicErrorResponse(w, r, errors.New("authorization header is missing"))
			return
		}
		//parse it (base 64)
		parts := strings.Split(authHeader, " ")

		if len(parts) != 2 || parts[0] != "Basic" {
			app.unauthorizedBasicErrorResponse(w, r, errors.New("authorization header is malformed"))
			return
		}

		//decode it
		decoded, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			app.unauthorizedBasicErrorResponse(w, r, err)
			return
		}

		//basic authentication username and password
		username := app.config.auth.basic.username
		password := app.config.auth.basic.password

		// username:pass:email -> just extract username and pass not email
		credentials := strings.SplitN(string(decoded), ":", 2)
		if len(credentials) != 2 || credentials[0] != username || credentials[1] != password {

			app.unauthorizedBasicErrorResponse(w, r, errors.New("invalid credentials"))
			return
		}
		//check the credentials

		next.ServeHTTP(w, r)
	})
}

func (app *application) AuthenticationTokenMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			app.unauthorizedErrorResponse(w, r, errors.New("authorization header is missing"))
			return
		}
		//parse it (base 64)
		parts := strings.Split(authHeader, " ") //Authorization: Bearer <token>

		if len(parts) != 2 || parts[0] != "Bearer" {
			app.unauthorizedErrorResponse(w, r, errors.New("authorization header is malformed"))
			return
		}

		token := parts[1]

		jwtToken, err := app.authenticator.ValidateToken(token)
		if err != nil {
			app.unauthorizedErrorResponse(w, r, err)
			return
		}

		claims, _ := jwtToken.Claims.(jwt.MapClaims)
		userID, err := strconv.ParseInt(fmt.Sprintf("%.f", claims["sub"]), 10, 64)
		if err != nil {
			app.unauthorizedErrorResponse(w, r, err)
			return
		}
		ctx := r.Context()
		user, err := app.getUser(ctx, userID)
		if err != nil {
			app.unauthorizedErrorResponse(w, r, err)
			return
		}

		ctx = context.WithValue(ctx, userContext, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})

}

// get user from either db or Redis
func (app *application) getUser(ctx context.Context, userID int64) (*store.User, error) {

	if !app.config.redis.isEnabled {
		return app.store.Users.GetByID(ctx, userID)

	}

	app.logger.Infow("cache hit", "key", "user", "id", userID)
	user, err := app.cacheStore.Users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user == nil {
		app.logger.Infow("fetching from DB", "id", userID)
		user, err = app.store.Users.GetByID(ctx, userID)
		if err != nil {
			return nil, err
		}

		if err := app.cacheStore.Users.Set(ctx, user); err != nil {
			return nil, err
		}
	}

	return user, nil
}

func (app *application) checkPostOwnership(requiredRole string, next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		//get user from context
		user := getUserFromContext(r)
		post := getPostFromContext(r)
		//check ig it is the users post

		if post.UserID == user.ID {
			next.ServeHTTP(w, r)
			return
		}
		allowed, err := app.checkRolePrecedence(ctx, user, requiredRole)

		if err != nil {
			app.internalServerErrorResponse(w, r, err)
			return
		}

		if !allowed {
			app.forbiddenErrorResponse(w, r, err)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (app *application) checkRolePrecedence(ctx context.Context, user *store.User, roleName string) (bool, error) {

	role, err := app.store.Roles.GetByName(ctx, roleName)

	if err != nil {
		return false, nil
	}
	return user.Role.Level >= role.Level, nil
}

func (app *application) RateLimiterMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if app.config.rateLimiter.IsEnabled {

			if allow, retryAfter := app.rateLimiter.Allow(r.RemoteAddr); !allow {
				app.rateLimitExceededResponse(w, r, retryAfter.String())
				return
			}

		}
		next.ServeHTTP(w, r)
	})
}
