package event

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

type Name string

type Event struct {
	Name
	Data any
}

type Listener interface {
	Listen(ctx context.Context, ev Event) error
}

type ListenerFunc func(ctx context.Context, ev Event) error

func (f ListenerFunc) Listen(ctx context.Context, ev Event) error {
	return f(ctx, ev)
}

type Dispatcher interface {
	Listen(event Name, l Listener)
	ListenFunc(event Name, fn ListenerFunc) Listener
	Dispatch(ctx context.Context, ev Event) error
	RemoveListener(event Name, l Listener)
}

func NewDispatcher() Dispatcher {
	return &dispatcher{
		handlers: map[Name][]Listener{},
	}
}

type dispatcher struct {
	handlers map[Name][]Listener
	sync.RWMutex
}

func (d *dispatcher) Listen(event Name, l Listener) {
	d.Lock()
	defer d.Unlock()
	d.handlers[event] = append(d.handlers[event], l)
}

type wrapper struct {
	Listener
}

func (d *dispatcher) ListenFunc(event Name, fn ListenerFunc) (l Listener) {
	l = &wrapper{fn}
	d.Listen(event, l)
	return
}

func (d *dispatcher) Dispatch(ctx context.Context, ev Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	handlers := func() (hs []Listener) {
		d.RLock()
		defer d.RUnlock()
		hs = make([]Listener, len(d.handlers[ev.Name]))
		copy(hs, d.handlers[ev.Name])
		return
	}()

	var errs []error
	for _, h := range handlers {
		err := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					switch t := r.(type) {
					case error:
						err = fmt.Errorf("panic: %w", t)
					default:
						err = fmt.Errorf("panic: %v", t)
					}
				}
			}()
			err = h.Listen(ctx, ev)
			return
		}()
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return DispatchError{errors: errs}
	}
	return nil
}

func (d *dispatcher) RemoveListener(event Name, l Listener) {
	d.Lock()
	defer d.Unlock()
	if i := slices.Index(d.handlers[event], l); i >= 0 {
		d.handlers[event] = slices.Delete(d.handlers[event], i, i+1)
	}
}

type DispatchError struct {
	errors []error
}

func (e DispatchError) Error() string {
	return errors.Join(e.errors...).Error()
}
