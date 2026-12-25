// Package events lets one domain react to another without the two calling each other. Handlers run in the
// transaction of the publisher: a refusal in a handler undoes the whole request.
package events

import (
	"context"
	"reflect"
)

type Bus struct {
	handlers map[reflect.Type][]func(context.Context, any) error
}

func NewBus() *Bus { return &Bus{map[reflect.Type][]func(context.Context, any) error{}} }

func On[E any](b *Bus, handle func(ctx context.Context, event E) error) {
	t := reflect.TypeFor[E]()
	b.handlers[t] = append(b.handlers[t], func(ctx context.Context, e any) error { return handle(ctx, e.(E)) })
}

func (b *Bus) Publish(ctx context.Context, event any) error {
	for _, handle := range b.handlers[reflect.TypeOf(event)] {
		if err := handle(ctx, event); err != nil {
			return err
		}
	}
	return nil
}
