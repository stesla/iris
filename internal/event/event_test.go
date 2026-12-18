package event

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

const testEvent Name = "test.event"

func TestEventDispatch(t *testing.T) {
	var event Event
	bus := NewDispatcher()
	bus.ListenFunc(testEvent, func(_ context.Context, ev Event) error {
		event = ev
		return nil
	})
	err := bus.Dispatch(context.Background(), Event{testEvent, 42})
	require.NoError(t, err)
	require.Equal(t, testEvent, event.Name)
	require.Equal(t, 42, event.Data)
}

func TestDispatchWithErrors(t *testing.T) {
	bus := NewDispatcher()
	bus.ListenFunc(testEvent, func(context.Context, Event) error {
		return errors.New("boom 1")
	})
	bus.ListenFunc(testEvent, func(context.Context, Event) error {
		return errors.New("boom 2")
	})
	err := bus.Dispatch(context.Background(), Event{testEvent, 42})
	require.Error(t, err)
	errs := err.(interface{ Unwrap() []error }).Unwrap()
	require.Len(t, errs, 2)
	require.EqualError(t, errs[0], "boom 1")
	require.EqualError(t, errs[1], "boom 2")
}

func TestDispatchWithPanic(t *testing.T) {
	bus := NewDispatcher()
	bus.ListenFunc(testEvent, func(context.Context, Event) error {
		panic("at the disco")
	})
	err := bus.Dispatch(context.Background(), Event{testEvent, 42})
	require.Error(t, err)
	errs := err.(interface{ Unwrap() []error }).Unwrap()
	require.Len(t, errs, 1)
	require.EqualError(t, errs[0], "panic: at the disco")
}

func TestRemoveListener(t *testing.T) {
	var called bool
	fn := func(context.Context, Event) error {
		called = true
		return nil
	}

	bus := NewDispatcher()
	l := bus.ListenFunc(testEvent, fn)
	bus.RemoveListener(testEvent, l)
	err := bus.Dispatch(context.Background(), Event{testEvent, 42})
	require.NoError(t, err)
	require.False(t, called)
}

func TestDispatchWithCanceledContext(t *testing.T) {
	bus := NewDispatcher()
	bus.ListenFunc(testEvent, func(context.Context, Event) error {
		panic("should not be called")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := bus.Dispatch(ctx, Event{testEvent, 42})
	require.EqualError(t, err, context.Canceled.Error())
}
