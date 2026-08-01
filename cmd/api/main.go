package main

import (
	"expvar"
	"runtime"
	"time"

	"github.com/Alireza1372/social/internal/auth"
	"github.com/Alireza1372/social/internal/db"
	"github.com/Alireza1372/social/internal/env"
	"github.com/Alireza1372/social/internal/mailer"
	"github.com/Alireza1372/social/internal/ratelimiter"
	"github.com/Alireza1372/social/internal/store"
	"github.com/Alireza1372/social/internal/store/cache"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

//	@title			GopherSocial API
//	@description	API for GopherSocial, a social network application.
//	@termsOfService	http://swagger.io/terms/

//	@contact.name	API Support
//	@contact.url	http://www.swagger.io/support
//	@contact.email	support@swagger.io

//	@license.name	Apache 2.0
//	@license.url	http://www.apache.org/licenses/LICENSE-2.0.html

//@BasePath	/v1

// @securityDefinitions.apikey	ApiKeyAuth
// @in							header
// @name						Authorization
// @description				Type "Bearer" followed by a space and JWT token.
func main() {

	cfg := config{
		addr:        env.GetString("ADDR", ":3000"),
		apiURL:      env.GetString("EXTERNAL_BACKEND_URL", "localhost:8080"),
		frontendURL: env.GetString("EXTERNAL_URL", "http://localhost:4000"),
		db: dbConfig{
			addr:         env.GetString("DB_ADDR", "postgres://admin:adminpassword@localhost/socialnetwork?sslmode=disable"),
			maxOpenConns: env.GetInt("DB_MAX_OPEN_CONNS", 30),
			maxIdleConns: env.GetInt("DB_MAX_IDLE_CONNS", 30),
			maxOpenTime:  env.GetString("DB_MAX_OPEN_time", "15m"),
		},
		env: env.GetString("ENV", "development"),
		mail: mailConfig{
			exp:       3 * 24 * time.Hour, // 3 days
			fromEmail: env.GetString("FROM_EMAIL", ""),
			mailTrap: maiTrapConfig{
				apiKey: env.GetString("MAILTRAP_API_KEY", ""),
			},
		},
		auth: authConfig{
			basic: basicAuthenticationConfig{
				username: env.GetString("AUTH_BASIC_USER", "admin"), password: env.GetString("AUTH_BASIC_PASS", "admin"),
			},
			token: tokenAuthenticationConfig{
				secret: env.GetString("JWT_AUTH_TOKEN_SECRET", "secret-123"),
				exp:    3 * 24 * time.Hour, //3 days
				iss:    "gopherSocial",
			},
		},
		redis: redisConfig{
			addr:      env.GetString("REDIS_ADDR", "localhost:6379"),
			pw:        env.GetString("REDIS_PW", ""),
			db:        env.GetInt("REDIS_DB", 0),
			isEnabled: env.GETBool("REDIS_ENABLED", true),
		},
		rateLimiter: ratelimiter.Config{
			RequestsPerTimeFrame: env.GetInt("RATELIMITER_REQUESTS_COUNT", 20),
			TimeFrame:            time.Second * 5,
			IsEnabled:            env.GETBool("RATE_LIMITER_ENABLED", true),
		},
	}

	//Logger
	logger := zap.Must(zap.NewProduction()).Sugar()
	defer logger.Sync()

	//DataBase
	db, err := db.New(cfg.db.addr,
		cfg.db.maxOpenConns, cfg.db.maxIdleConns, cfg.db.maxOpenTime)

	if err != nil {
		logger.Fatal(err)
	}

	defer db.Close()

	//mailer

	mailTrap, err := mailer.NewMailTrapClient(cfg.mail.mailTrap.apiKey, cfg.mail.fromEmail)
	if err != nil {
		logger.Fatal(err)
	}

	logger.Info("database connection pool has been established.")
	store := store.NewStorage(db)

	//Redis
	var redisDb *redis.Client
	if cfg.redis.isEnabled {
		redisDb = cache.NewRedisClient(cfg.redis.addr, cfg.redis.pw, cfg.redis.db)
		logger.Infow("redis cache connection pool has been established.")
	}

	cacheStorage := cache.NewRedisStorage(redisDb)

	rateLimiter := ratelimiter.NewFixedWindowRateLimiter(cfg.rateLimiter.RequestsPerTimeFrame, cfg.rateLimiter.TimeFrame)

	//authenticator
	jwtAuthenticator := auth.NewJWTAuthenticator(cfg.auth.token.secret, cfg.auth.token.iss, cfg.auth.token.iss)
	app := &application{
		config:        cfg,
		store:         store,
		logger:        logger,
		mailer:        mailTrap,
		authenticator: jwtAuthenticator,
		cacheStore:    cacheStorage,
		rateLimiter:   rateLimiter,
	}

	//Metrics collected
	expvar.NewString("Version").Set(version)
	expvar.Publish("database", expvar.Func(func() any {
		return db.Stats()
	}))

	expvar.Publish("goroutine", expvar.Func(func() any {
		return runtime.NumGoroutine()
	}))

	

	mux := app.mount()

	logger.Fatal(app.run(mux))

}
