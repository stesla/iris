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
	d.RLock()
	defer d.RUnlock()
	var errs []error
	for _, h := range d.handlers[ev.Name] {
		err := func() (err error) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			defer func() {
				if r := recover(); r != nil {
					err = panicError{value: r}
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
		return errors.Join(errs...)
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

type panicError struct {
	value any
}

func (pe panicError) Error() string {
	return fmt.Sprintf("panic: %v", pe.value)
}
