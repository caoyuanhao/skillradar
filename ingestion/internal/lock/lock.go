// Package lock implements a single-instance Redis lock (SET NX PX + token).
// It prevents two replicas from syncing the same company at the same time.
// The Postgres row lock in store.ApplySync is the correctness backstop; this
// lock avoids the wasted ATS requests.
package lock

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// releaseScript deletes the key only if it still holds our token, so an
// expired-and-reacquired lock is never released by its previous owner.
var releaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0`)

type Locker struct {
	rdb redis.UniversalClient
}

func New(rdb redis.UniversalClient) *Locker { return &Locker{rdb: rdb} }

type Lock struct {
	rdb   redis.UniversalClient
	key   string
	token string
}

// TryLock acquires key for ttl. ok is false when someone else holds it.
func (l *Locker) TryLock(ctx context.Context, key string, ttl time.Duration) (lk *Lock, ok bool, err error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, false, err
	}
	token := hex.EncodeToString(buf)
	err = l.rdb.SetArgs(ctx, key, token, redis.SetArgs{Mode: "NX", TTL: ttl}).Err()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &Lock{rdb: l.rdb, key: key, token: token}, true, nil
}

// Unlock releases the lock if it is still ours. Returns false if it had
// already expired (or been taken over).
func (lk *Lock) Unlock(ctx context.Context) (bool, error) {
	n, err := releaseScript.Run(ctx, lk.rdb, []string{lk.key}, lk.token).Int()
	return n == 1, err
}
