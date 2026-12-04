package handler

import (
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Streams send only invalidations. Ticket data and ownership checks stay in
// the existing APIs. Audience 0 is the staff inbox.
type supportTicketUpdates struct {
	mu        sync.Mutex
	listeners map[int64]map[chan struct{}]struct{}
}

func (u *supportTicketUpdates) subscribe(owner int64) (chan struct{}, func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.listeners == nil {
		u.listeners = make(map[int64]map[chan struct{}]struct{})
	}
	limit := 6
	if owner == 0 {
		limit = 64
	}
	if len(u.listeners[owner]) >= limit {
		return nil, nil
	}
	if u.listeners[owner] == nil {
		u.listeners[owner] = make(map[chan struct{}]struct{})
	}
	changes := make(chan struct{}, 1)
	u.listeners[owner][changes] = struct{}{}
	return changes, func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		delete(u.listeners[owner], changes)
		if len(u.listeners[owner]) == 0 {
			delete(u.listeners, owner)
		}
	}
}

func (u *supportTicketUpdates) publish(owner int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	notify := func(audience int64) {
		for changes := range u.listeners[audience] {
			select {
			case changes <- struct{}{}:
			default: // A pending invalidation already covers this change.
			}
		}
	}
	notify(0)
	if owner > 0 {
		notify(owner)
	}
}

func (h *SupportTicketHandler) respondToChange(c *gin.Context, detail *service.SupportTicketDetail, err error) {
	if err == nil && detail != nil {
		h.updates.publish(detail.Ticket.UserID)
	}
	supportTicketRespond(c, detail, err)
}

func (h *SupportTicketHandler) Events(c *gin.Context) {
	if owner, ok := supportTicketCaller(c); ok {
		h.streamUpdates(c, owner)
	}
}

func (h *SupportTicketHandler) AdminEvents(c *gin.Context) {
	if _, ok := supportTicketCaller(c); ok {
		h.streamUpdates(c, 0)
	}
}

func (h *SupportTicketHandler) streamUpdates(c *gin.Context, owner int64) {
	ctx := c.Request.Context()
	if !h.service.Enabled(ctx) {
		response.ErrorFrom(c, service.ErrSupportTicketDisabled)
		return
	}
	changes, unsubscribe := h.updates.subscribe(owner)
	if changes == nil {
		c.Status(http.StatusTooManyRequests)
		return
	}
	defer unsubscribe()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no")
	write := func(frame string) bool {
		if _, err := c.Writer.WriteString(frame); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}
	// Resync on connect, and periodically recheck login and feature access.
	if !write("data: refresh\n\n") {
		return
	}
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(40 * time.Second)
	defer lifetime.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-lifetime.C:
			return
		case <-heartbeat.C:
			if !write(": keepalive\n\n") {
				return
			}
		case <-changes:
			if !write("data: refresh\n\n") {
				return
			}
		}
	}
}
