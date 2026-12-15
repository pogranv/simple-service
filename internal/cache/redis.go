package cache

import (
	"context"
	"encoding/json"

	"github.com/redis/go-redis/v9"

	"simple-service/analytics"
)

const key = "analyze:latest"

// Store keeps the latest analytics result.
type Store interface {
	Save(ctx context.Context, res analytics.Result) error
	Load(ctx context.Context) (analytics.Result, error)
}

type Redis struct {
	client *redis.Client
}

func NewRedis(addr string) *Redis {
	return &Redis{client: redis.NewClient(&redis.Options{Addr: addr})}
}

func (r *Redis) Save(ctx context.Context, res analytics.Result) error {
	body, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, key, body, 0).Err()
}

func (r *Redis) Load(ctx context.Context) (analytics.Result, error) {
	body, err := r.client.Get(ctx, key).Bytes()
	if err != nil {
		return analytics.Result{}, err
	}
	var res analytics.Result
	if err := json.Unmarshal(body, &res); err != nil {
		return analytics.Result{}, err
	}
	return res, nil
}
