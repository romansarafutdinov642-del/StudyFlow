package task

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisCache(client *redis.Client, ttl time.Duration) *RedisCache {
	return &RedisCache{client: client, ttl: ttl}
}

func cacheKey(taskID int64) string {
	return "task:" + strconv.FormatInt(taskID, 10)
}

func (c *RedisCache) Get(ctx context.Context, taskID int64) (Task, bool, error) {
	var task Task
	body, err := c.client.Get(ctx, cacheKey(taskID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return task, false, nil
	}
	if err != nil {
		return task, false, err
	}
	err = json.Unmarshal(body, &task)
	return task, err == nil, err
}

func (c *RedisCache) Set(ctx context.Context, task Task) error {
	body, err := json.Marshal(task)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, cacheKey(task.ID), body, c.ttl).Err()
}

func (c *RedisCache) Delete(ctx context.Context, taskID int64) error {
	return c.client.Del(ctx, cacheKey(taskID)).Err()
}
