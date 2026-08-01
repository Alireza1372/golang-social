package auth

import (
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

type JWTAuthenticator struct {
	secret   string
	audience string
	issue    string
}

func NewJWTAuthenticator(secret string, audience string, issue string) *JWTAuthenticator {
	return &JWTAuthenticator{
		secret:   secret,
		audience: audience,
		issue:    issue,
	}

}

func (j *JWTAuthenticator) GenerateToken(claims jwt.Claims) (string, error) {

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(j.secret))
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

func (j *JWTAuthenticator) ValidateToken(token string) (*jwt.Token, error) {

	return jwt.Parse(token, func(t *jwt.Token) (any, error) {

		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected sign in method %v", t.Header["alg"])
		}
		return []byte(j.secret), nil

	},
		jwt.WithExpirationRequired(),
		jwt.WithAudience(j.audience),
		jwt.WithIssuer(j.audience),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
	)

}
