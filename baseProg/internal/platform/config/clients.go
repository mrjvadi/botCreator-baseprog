package config

import (
	"context"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// MongoDatabaseName extracts the database name from a Mongo URL's path
// segment (e.g. "mongodb://host/baseprog" -> "baseprog"), defaulting to
// "baseprog" — every service shares one MONGO_URL, so they've always
// shared one database name too (just different collections within it);
// this was previously duplicated per-service, now built once in main.go.
func MongoDatabaseName(raw string) string {
	u, err := url.Parse(raw)
	if err == nil && (u.Scheme == "mongodb" || u.Scheme == "mongodb+srv") {
		if name := strings.Trim(u.Path, "/"); name != "" {
			return name
		}
	}
	return "baseprog"
}

// NewRedisClient/NewMongoClient/NewElasticsearchClient build the ONE
// shared connection of each kind main.go passes into every service that
// needs it — replacing the connect+ping+fatal-or-degrade boilerplate 8
// of 10 services used to independently copy-paste. The connection
// itself is built non-fatally here (nil + a log line on failure);
// fatal-vs-degrade stays each service's OWN decision when it receives
// the (possibly nil) client — currency still refuses to start without
// Redis, weather/translation/movies/etc. still degrade gracefully,
// exactly as before. A shared-fatal-at-this-layer design was
// deliberately rejected: it would turn a Redis outage into a hard
// startup failure for services that don't need Redis to be up, which
// none of them do today.

func NewRedisClient(cfg RedisConfig) *redis.Client {
	opts, err := redis.ParseURL(cfg.URL)
	if err != nil {
		log.Printf("config: invalid REDIS_URL %q: %v — Redis-dependent features disabled", cfg.URL, err)
		return nil
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("config: redis unavailable (%v) — Redis-dependent features disabled", err)
		return nil
	}
	return rdb
}

func NewMongoClient(ctx context.Context, cfg MongoConfig) *mongo.Client {
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.URL))
	if err != nil {
		log.Printf("config: invalid MONGO_URL %q: %v — Mongo-dependent features disabled", cfg.URL, err)
		return nil
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		log.Printf("config: mongo unavailable (%v) — Mongo-dependent features disabled", err)
		return nil
	}
	return client
}

func NewElasticsearchClient(cfg ElasticsearchConfig) *elasticsearch.Client {
	if !cfg.Enabled {
		return nil
	}
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{cfg.URL}})
	if err != nil {
		log.Printf("config: invalid ELASTICSEARCH_URL %q: %v — search-dependent features disabled", cfg.URL, err)
		return nil
	}
	res, err := client.Ping()
	if err != nil {
		log.Printf("config: elasticsearch unavailable (%v) — search-dependent features disabled", err)
		return nil
	}
	defer res.Body.Close()
	if res.IsError() {
		log.Printf("config: elasticsearch ping error (%s) — search-dependent features disabled", res.Status())
		return nil
	}
	return client
}
