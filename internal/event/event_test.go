package event

import (
	"context"
	"errors"
	"sync"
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
	require.IsType(t, DispatchError{}, err)
	de := err.(DispatchError)
	require.EqualError(t, de.errors[0], "boom 1")
	require.EqualError(t, de.errors[1], "boom 2")
}

func TestDispatchWithPanic(t *testing.T) {
	bus := NewDispatcher()
	bus.ListenFunc(testEvent, func(context.Context, Event) error {
		panic("at the disco")
	})
	err := bus.Dispatch(context.Background(), Event{testEvent, 42})
	require.EqualError(t, err, "panic: at the disco")
}

func TestDispatchWithCanceledContext(t *testing.T) {
	bus := NewDispatcher()
	bus.ListenFunc(testEvent, func(context.Context, Event) error {
		panic("should not be called")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := bus.Dispatch(ctx, Event{testEvent, 42})
	require.Equal(t, err, context.Canceled)
}

func TestDispatchConcurrency(t *testing.T) {
	bus := NewDispatcher()

	results := make(chan Event, 50)

	l := func(_ context.Context, ev Event) error {
		results <- ev
		return nil
	}
	bus.ListenFunc(testEvent, l)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Go(func() { bus.ListenFunc(testEvent, l) })
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			event := Event{testEvent, id}
			err := bus.Dispatch(context.Background(), event)
			require.NoError(t, err)
		}(i)
	}
	wg.Wait()

	close(results)
	require.GreaterOrEqual(t, len(results), 5)
	require.LessOrEqual(t, len(results), 30)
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

func TestRemoveListenerThatIsNotThere(t *testing.T) {
	bus := NewDispatcher()
	l := ListenerFunc(func(context.Context, Event) error {
		return nil
	})
	require.NotPanics(t, func() {
		bus.RemoveListener(testEvent, l)
	})
}
