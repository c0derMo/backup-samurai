package lib

type EventListener[T any] func(T)

type EventManager[T any] struct {
	listeners map[string][]EventListener[T]
}

func NewEventManager[T any]() EventManager[T] {
	return EventManager[T]{
		listeners: make(map[string][]EventListener[T]),
	}
}

func (m *EventManager[T]) On(event string, listener EventListener[T]) {
	m.listeners[event] = append(m.listeners[event], listener)
}

func (m *EventManager[T]) Invoke(event string, data T) {
	for _, listener := range m.listeners[event] {
		listener(data)
	}
}
