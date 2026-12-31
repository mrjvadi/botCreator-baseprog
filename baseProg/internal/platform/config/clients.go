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
// "baseprog".
func MongoDatabaseName(raw string) string {
	u, err := url.Parse(raw)
	if err == nil && (u.Scheme == "mongodb" || u.Scheme == "mongodb+srv") {
		if name := strings.Trim(u.Path, "/"); name != "" {
			return name
		}
	}
	return "baseprog"
}

// Shared infrastructure clients (A2-P1-03, A2-P1-04, A2-P1-19): ONE
// client of each kind is built in main and injected everywhere. A
// client is always constructed when its URL parses — a failed ping at
// startup no longer nils it for the process lifetime, because the
// driver reconnects when the server returns; readiness (not a nil
// client) reports the outage, and quota/key/traffic paths fail
// closed meanwhile. URLs are never logged: they can carry
// credentials, so logs name only the variable and the failure class.

func NewRedisClient(cfg RedisConfig) *redis.Client {
	opts, err := redis.ParseURL(cfg.URL)
	if err != nil {
		log.Printf("config: REDIS_URL is invalid; Redis-dependent paths fail closed")
		return nil
	}
	opts.DialTimeout = 5 * time.Second
	opts.ReadTimeout = 5 * time.Second
	opts.WriteTimeout = 5 * time.Second
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("config: redis not reachable at startup; client kept, readiness red until it returns")
	}
	return rdb
}

func NewMongoClient(ctx context.Context, cfg MongoConfig) *mongo.Client {
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.URL).
		SetServerSelectionTimeout(5 * time.Second))
	if err != nil {
		log.Printf("config: MONGO_URL is invalid; Mongo-dependent paths fail closed")
		return nil
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		log.Printf("config: mongo not reachable at startup; client kept and will reconnect")
	}
	return client
}

func NewElasticsearchClient(cfg ElasticsearchConfig) *elasticsearch.Client {
	if !cfg.Enabled {
		return nil
	}
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{cfg.URL}})
	if err != nil {
		log.Printf("config: ELASTICSEARCH_URL is invalid; search-dependent paths fail closed")
		return nil
	}
	return client
}
