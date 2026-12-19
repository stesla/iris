package telnet

import (
	"context"
	"math"

	"github.com/stesla/iris/internal/event"
)

type OptionState interface {
	Allow(them, us bool) OptionState
	AllowThem(bool) OptionState
	AllowUs(bool) OptionState
	DisableBoth(ctx context.Context) OptionState
	DisableThem(ctx context.Context) OptionState
	DisableUs(ctx context.Context) OptionState
	EnableBoth(ctx context.Context) OptionState
	EnableThem(ctx context.Context) OptionState
	EnableUs(ctx context.Context) OptionState

	Enabled() (them, us bool)
	EnabledForThem() bool
	EnabledForUs() bool
	Option() byte
	Waiting() bool
}

type OptionMap interface {
	event.Listener
	Get(opt byte) OptionState
	set(OptionState)
}

func NewOptionMap() OptionMap {
	result := &optionMap{
		m: make(map[byte]*optionState, math.MaxUint8),
	}
	return result
}

type optionMap struct {
	m map[byte]*optionState
}

func (m *optionMap) Get(opt byte) OptionState {
	return m.get(opt)
}

func (m *optionMap) get(opt byte) *optionState {
	if _, found := m.m[opt]; !found {
		m.m[opt] = &optionState{opt: opt}
	}
	return m.m[opt]
}

func (m *optionMap) Listen(ctx context.Context, ev event.Event) error {
	negotiation := ev.Data.(Negotiation)
	opt := m.get(negotiation.Opt)
	opt.receive(ctx, negotiation.Cmd)
	return nil
}

func (m *optionMap) set(opt OptionState) {
	m.get(opt.Option()).copyFrom(opt)
}

type qState int

const (
	qNo qState = 0 + iota
	qYes
	qWantNoEmpty
	qWantNoOpposite
	qWantYesEmpty
	qWantYesOpposite
)

type optionState struct {
	opt       byte
	allowThem bool
	them      qState
	allowUs   bool
	us        qState
}

func (o *optionState) copyFrom(from OptionState) {
	opt := from.(*optionState)
	o.allowThem = opt.allowThem
	o.allowUs = opt.allowUs
	o.them = opt.them
	o.us = opt.us
}

func (o *optionState) Allow(them, us bool) OptionState {
	o.AllowThem(them)
	o.AllowUs(us)
	return o
}

func (o *optionState) AllowThem(allow bool) OptionState {
	o.allowThem = allow
	return o
}

func (o *optionState) AllowUs(allow bool) OptionState {
	o.allowUs = allow
	return o
}

func (o *optionState) DisableBoth(ctx context.Context) OptionState {
	o.DisableThem(ctx)
	o.DisableUs(ctx)
	return o
}

func (o *optionState) DisableThem(ctx context.Context) OptionState {
	o.disable(ctx, &o.them, DONT)
	return o
}

func (o *optionState) DisableUs(ctx context.Context) OptionState {
	o.disable(ctx, &o.us, WONT)
	return o
}

func (o *optionState) EnableBoth(ctx context.Context) OptionState {
	o.EnableThem(ctx)
	o.EnableUs(ctx)
	return o
}

func (o *optionState) EnableThem(ctx context.Context) OptionState {
	o.enable(ctx, &o.them, DO)
	return o
}

func (o *optionState) EnableUs(ctx context.Context) OptionState {
	o.enable(ctx, &o.us, WILL)
	return o
}

func (o *optionState) Enabled() (them, us bool) { return o.EnabledForThem(), o.EnabledForUs() }
func (o *optionState) EnabledForThem() bool     { return o.them == qYes }
func (o *optionState) EnabledForUs() bool       { return o.us == qYes }

func (o *optionState) Option() byte { return o.opt }

func (o *optionState) Waiting() bool { return o.them > qYes || o.us > qYes }

func (o *optionState) disable(ctx context.Context, state *qState, b byte) {
	switch *state {
	case qNo:
		// ignore
	case qYes:
		*state = qWantNoEmpty
		dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(b)})
	case qWantNoEmpty:
		// ignore
	case qWantNoOpposite:
		*state = qWantNoEmpty
	case qWantYesEmpty:
		*state = qWantYesOpposite
	case qWantYesOpposite:
		// ignore
	}
}

func (o *optionState) enable(ctx context.Context, state *qState, b byte) {
	switch *state {
	case qNo:
		*state = qWantYesEmpty
		dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(b)})
	case qYes:
		// ignore
	case qWantNoEmpty:
		*state = qWantNoOpposite
	case qWantNoOpposite:
		// ignore
	case qWantYesEmpty:
		// ignore
	case qWantYesOpposite:
		*state = qWantYesEmpty
	}
}

func (o *optionState) receive(ctx context.Context, b byte) {
	var themBefore, usBefore = o.them, o.us
	var allow *bool
	var state *qState
	var accept byte
	var reject byte
	switch b {
	case DO, DONT:
		allow = &o.allowUs
		state = &o.us
		accept = WILL
		reject = WONT
	case WILL, WONT:
		allow = &o.allowThem
		state = &o.them
		accept = DO
		reject = DONT
	}
	switch b {
	case DO, WILL:
		switch *state {
		case qNo:
			if *allow {
				*state = qYes
				dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(accept)})
			} else {
				dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(reject)})
			}
		case qYes:
			// ignore
		case qWantNoEmpty:
			*state = qNo
		case qWantNoOpposite:
			*state = qYes
		case qWantYesEmpty:
			*state = qYes
		case qWantYesOpposite:
			*state = qWantNoEmpty
			dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(reject)})
		}
	case DONT, WONT:
		switch *state {
		case qNo:
			// ignore
		case qYes:
			*state = qNo
			dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(reject)})
		case qWantNoEmpty:
			*state = qNo
		case qWantNoOpposite:
			*state = qWantYesEmpty
			dispatch(ctx, event.Event{Name: EventSend, Data: o.sendCmd(accept)})
		case qWantYesEmpty:
			*state = qNo
		case qWantYesOpposite:
			*state = qNo
		}
	}
	resolvedThem := themBefore != o.them && o.them <= qYes
	resolvedUs := usBefore != o.us && o.us <= qYes
	if resolvedThem || resolvedUs {
		dispatch(ctx, event.Event{Name: EventOption, Data: OptionData{
			OptionState:  o,
			ResolvedThem: resolvedThem,
			ResolvedUs:   resolvedUs,
		}})
	}

}

func (o *optionState) sendCmd(b byte) any {
	return []byte{IAC, b, o.opt}
}
