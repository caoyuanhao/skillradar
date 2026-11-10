package lock

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func setup(t *testing.T) (*Locker, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return New(rdb), mr
}

func TestMutualExclusion(t *testing.T) {
	l, _ := setup(t)
	ctx := context.Background()

	a, ok, err := l.TryLock(ctx, "k", time.Minute)
	if err != nil || !ok {
		t.Fatalf("first lock: ok=%v err=%v", ok, err)
	}
	if _, ok, _ := l.TryLock(ctx, "k", time.Minute); ok {
		t.Fatal("second lock should fail while held")
	}
	if released, err := a.Unlock(ctx); err != nil || !released {
		t.Fatalf("unlock: %v %v", released, err)
	}
	if _, ok, _ := l.TryLock(ctx, "k", time.Minute); !ok {
		t.Fatal("lock should be free after unlock")
	}
}

func TestStaleOwnerCannotRelease(t *testing.T) {
	l, mr := setup(t)
	ctx := context.Background()

	old, _, _ := l.TryLock(ctx, "k", time.Second)
	mr.FastForward(2 * time.Second) // old lock expires
	newer, ok, _ := l.TryLock(ctx, "k", time.Minute)
	if !ok {
		t.Fatal("expired lock should be acquirable")
	}
	if released, _ := old.Unlock(ctx); released {
		t.Fatal("previous owner released someone else's lock")
	}
	if _, ok, _ := l.TryLock(ctx, "k", time.Minute); ok {
		t.Fatal("new owner's lock was lost")
	}
	if released, _ := newer.Unlock(ctx); !released {
		t.Fatal("new owner could not release")
	}
}
