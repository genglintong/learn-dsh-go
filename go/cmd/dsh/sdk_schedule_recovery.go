package main

import (
	"context"
	"slices"
)

// A flight can cross several generations: a child can wake its lead after
// the current turn finishes. Never wait while owning the task or session lock.
func (s *sdkSession) scheduleIdle(ctx context.Context) <-chan struct{} {
	idle := make(chan struct{})
	go func() {
		defer close(idle)
		_ = s.wait(ctx)
	}()
	return idle
}

func (s *sdkSession) scheduleAt(target string, index int) (sdkUserMessage, bool) {
	var message sdkUserMessage
	switch {
	case target == "next-turn" && index >= 0 && index < len(s.queue):
		message = s.queue[index].message
	case target == "next-step" && index >= 0 && index < len(s.directory.notices):
		message = s.directory.notices[index]
	}
	return message, message.Source["kind"] == "schedule"
}

func (s *sdkSession) removeScheduleLocked(target string, index int) {
	if target == "next-turn" {
		s.queue = slices.Delete(s.queue, index, index+1)
	} else {
		s.directory.notices = slices.Delete(s.directory.notices, index, index+1)
	}
}

// A receipt proves admission, not execution. The recovered inbox determines
// whether this occurrence still owns a slot. A running agent drains its own
// queue. Only an idle agent needs remove + followup with the original ID.
func (s *sdkSession) resumeSchedule(ctx context.Context, id string) (<-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.failure != nil {
		return nil, s.failure
	}
	for _, target := range []string{"next-turn", "next-step"} {
		size := len(s.queue)
		if target == "next-step" {
			size = len(s.directory.notices)
		}
		for i := 0; i < size; i++ {
			message, ok := s.scheduleAt(target, i)
			if !ok || message.ID != id {
				continue
			}
			if s.idle == nil && s.maintenance == nil && s.children.idle == nil {
				remove := sdkInboxSplice{Target: target, Start: i, RemovedCount: 1, Outcome: "canceled", Inserted: []sdkUserMessage{}}
				if err := s.recordLocked("agent/inbox/spliced", remove, true); err != nil {
					return nil, err
				}
				s.removeScheduleLocked(target, i)
				if err := s.recordLocked("agent/inbox/spliced", nextTurnSplice(len(s.queue), 0, message), true); err != nil {
					return nil, err
				}
				prompt, _ := message.prompt()
				s.queueAdmittedLocked(message, prompt)
			}
			return s.scheduleIdle(ctx), nil
		}
	}
	return nil, nil
}
