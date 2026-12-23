package outbox

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"strconv"
	"sync"
	"time"

	"pulsepay/internal/model"
	"pulsepay/internal/repo"
	"pulsepay/internal/service"
)

const (
	workers        = 6
	perTenantInFly = 4
	maxAttempts    = 6
)

var backoff = []time.Duration{
	time.Second,
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
}

type Dispatcher struct {
	repo   *repo.Repo
	svc    *service.Service
	client *http.Client
	mu     sync.Mutex
	sems   map[string]chan struct{}
}

func New(r *repo.Repo, svc *service.Service) *Dispatcher {
	return &Dispatcher{
		repo:   r,
		svc:    svc,
		client: &http.Client{Timeout: 15 * time.Second},
		sems:   make(map[string]chan struct{}),
	}
}

func (d *Dispatcher) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.loop(ctx)
		}()
	}
	wg.Wait()
}

func (d *Dispatcher) loop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		ev, tenant, err := d.repo.ClaimEvent(ctx, d.saturated())
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("claim webhook event", "err", err)
			if !sleep(ctx, 300*time.Millisecond) {
				return
			}
			continue
		}
		if ev == nil {
			if !sleep(ctx, 100*time.Millisecond) {
				return
			}
			continue
		}
		ch := d.sem(ev.TenantID)
		select {
		case ch <- struct{}{}:
		default:
			if err := d.repo.ReleaseEventLock(ctx, ev.ID); err != nil {
				slog.Warn("release event lock", "id", ev.ID, "err", err)
			}
			if !sleep(ctx, 20*time.Millisecond) {
				return
			}
			continue
		}
		d.deliver(ctx, ev, tenant)
		<-ch
	}
}

func (d *Dispatcher) sem(tenantID string) chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	ch, ok := d.sems[tenantID]
	if !ok {
		ch = make(chan struct{}, perTenantInFly)
		d.sems[tenantID] = ch
	}
	return ch
}

func (d *Dispatcher) saturated() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, 0, len(d.sems))
	for id, ch := range d.sems {
		if len(ch) >= cap(ch) {
			out = append(out, id)
		}
	}
	return out
}

func (d *Dispatcher) deliver(ctx context.Context, ev *model.WebhookEvent, tenant *model.Tenant) {
	superseded, err := d.svc.SupersedeIfNewer(ctx, ev.ID, ev.PayoutID)
	if err != nil {
		slog.Error("supersede check", "id", ev.ID, "err", err)
		if rerr := d.repo.ReleaseEventLock(ctx, ev.ID); rerr != nil {
			slog.Warn("release event lock", "id", ev.ID, "err", rerr)
		}
		return
	}
	if superseded {
		return
	}
	if tenant == nil || tenant.WebhookURL == "" {
		d.recordFailure(ev, 0, "tenant webhook_url is empty")
		return
	}
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(tenant.WebhookSecret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(ev.Payload)
	sig := fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tenant.WebhookURL, bytes.NewReader(ev.Payload))
	if err != nil {
		d.recordFailure(ev, 0, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-PulsePay-Signature", sig)
	resp, err := d.client.Do(req)
	if err != nil {
		d.recordFailure(ev, 0, err.Error())
		return
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := d.repo.MarkEventDelivered(ctx, ev.ID, resp.StatusCode); err != nil {
			slog.Error("mark event delivered", "id", ev.ID, "err", err)
		}
		return
	}
	d.recordFailure(ev, resp.StatusCode, fmt.Sprintf("status %d", resp.StatusCode))
}

func (d *Dispatcher) recordFailure(ev *model.WebhookEvent, status int, msg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	attempt := ev.Attempts + 1
	if attempt >= maxAttempts {
		if err := d.repo.MarkEventDead(ctx, ev.ID, status, msg); err != nil {
			slog.Error("mark event dead", "id", ev.ID, "err", err)
		}
		return
	}
	base := backoff[attempt-1]
	delay := time.Duration(float64(base) * (0.8 + 0.4*rand.Float64()))
	if err := d.repo.RescheduleEvent(ctx, ev.ID, status, msg, time.Now().Add(delay)); err != nil {
		slog.Error("reschedule event", "id", ev.ID, "err", err)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
