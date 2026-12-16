package sources

import (
	"context"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// changed tells the runtime that what it reads has changed. A nil hook means
// no runtime is listening.
func (s *IRCService) changed() {
	if s.OnChange != nil {
		s.OnChange()
	}
}

// AddNetwork saves a network and tells the runtime.
func (s *IRCService) AddNetwork(ctx context.Context, in IRCNetworkInput, by domain.Actor) (IRCNetworkView, error) {
	v, err := s.addNetwork(ctx, in, by)
	if err == nil {
		s.changed()
	}
	return v, err
}

// ChangeNetwork edits a network and tells the runtime, which reconnects it.
func (s *IRCService) ChangeNetwork(ctx context.Context, id int64, in IRCNetworkInput, by domain.Actor) (IRCNetworkView, error) {
	v, err := s.changeNetwork(ctx, id, in, by)
	if err == nil {
		s.changed()
	}
	return v, err
}

// RemoveNetwork deletes a network and tells the runtime, which disconnects it.
func (s *IRCService) RemoveNetwork(ctx context.Context, id int64) error {
	err := s.removeNetwork(ctx, id)
	if err == nil {
		s.changed()
	}
	return err
}

// AddChannel saves a channel and tells the runtime.
func (s *IRCService) AddChannel(ctx context.Context, networkID int64, in IRCChannelInput, by domain.Actor) (IRCChannelView, error) {
	v, err := s.addChannel(ctx, networkID, in, by)
	if err == nil {
		s.changed()
	}
	return v, err
}

// ChangeChannel edits a channel and tells the runtime.
func (s *IRCService) ChangeChannel(ctx context.Context, id int64, in IRCChannelInput, by domain.Actor) (IRCChannelView, error) {
	v, err := s.changeChannel(ctx, id, in, by)
	if err == nil {
		s.changed()
	}
	return v, err
}

// RemoveChannel deletes a channel and tells the runtime.
func (s *IRCService) RemoveChannel(ctx context.Context, id int64) error {
	err := s.removeChannel(ctx, id)
	if err == nil {
		s.changed()
	}
	return err
}

// AddRule saves a rule with its Source and tells the runtime.
func (s *IRCService) AddRule(ctx context.Context, in IRCRuleInput, by domain.Actor) (IRCRuleView, error) {
	v, err := s.addRule(ctx, in, by)
	if err == nil {
		s.changed()
	}
	return v, err
}

// ChangeRule edits a rule and tells the runtime, which rebuilds its matcher.
func (s *IRCService) ChangeRule(ctx context.Context, id int64, in IRCRuleInput, by domain.Actor) (IRCRuleView, error) {
	v, err := s.changeRule(ctx, id, in, by)
	if err == nil {
		s.changed()
	}
	return v, err
}

// RemoveRule deletes a rule with its Source and tells the runtime.
func (s *IRCService) RemoveRule(ctx context.Context, id int64) error {
	err := s.removeRule(ctx, id)
	if err == nil {
		s.changed()
	}
	return err
}
