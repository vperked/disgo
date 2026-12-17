package bot

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/httpserver"
	"github.com/disgoorg/disgo/internal/xdebug"
)

var _ EventManager = (*eventManagerImpl)(nil)

// NewEventManager returns a new [EventManager] with the [EventManagerConfigOpt] values applied.
func NewEventManager(client *Client, opts ...EventManagerConfigOpt) EventManager {
	cfg := defaultEventManagerConfig()
	cfg.apply(opts)

	m := &eventManagerImpl{
		client:             client,
		logger:             cfg.Logger,
		asyncEventsEnabled: cfg.AsyncEventsEnabled,
		concurrent:         cfg.ConcurrentDispatch,
		gatewayHandlers:    cfg.GatewayHandlers,
		httpServerHandler:  cfg.HTTPServerHandler,
	}
	listeners := append([]EventListener(nil), cfg.EventListeners...)
	m.eventListeners.Store(&listeners)
	return m
}

// EventManager lets you listen for specific events triggered by raw Gateway events.
type EventManager interface {
	// AddEventListeners adds one or more [EventListener] values to the [EventManager].
	AddEventListeners(eventListeners ...EventListener)

	// RemoveEventListeners removes one or more [EventListener] values from the [EventManager].
	RemoveEventListeners(eventListeners ...EventListener)

	// HandleGatewayEvent calls the correct [GatewayEventHandler] for the payload.
	HandleGatewayEvent(gateway gateway.Gateway, eventType gateway.EventType, sequenceNumber int, event gateway.EventData)

	// HandleHTTPEvent calls the [HTTPServerEventHandler] for the payload.
	HandleHTTPEvent(respondFunc httpserver.RespondFunc, event httpserver.EventInteractionCreate)

	// DispatchEvent dispatches a new [Event] to the [Client]'s [EventListener] values.
	DispatchEvent(event Event)
}

// EventListener is used to create new [EventListener] to listen to events.
type EventListener interface {
	// OnEvent is called for every [Event] dispatched by the [EventManager].
	OnEvent(event Event)
}

// NewListenerFunc returns a new [EventListener] for the given func(e E).
func NewListenerFunc[E Event](f func(e E)) EventListener {
	return &listenerFunc[E]{f: f}
}

type listenerFunc[E Event] struct {
	f func(e E)
}

func (l *listenerFunc[E]) OnEvent(e Event) {
	if event, ok := e.(E); ok {
		l.f(event)
	}
}

// NewListenerChan returns a new [EventListener] which sends events of type E to the given chan<- E.
func NewListenerChan[E Event](c chan<- E) EventListener {
	return &listenerChan[E]{c: c}
}

type listenerChan[E Event] struct {
	c chan<- E
}

func (l *listenerChan[E]) OnEvent(e Event) {
	if event, ok := e.(E); ok {
		l.c <- event
	}
}

// Event is the basic interface each event implements.
type Event interface {
	// Client returns the [Client] which received the event.
	Client() *Client
	// SequenceNumber returns the gateway sequence number of the event.
	SequenceNumber() int
}

// GatewayEventHandler is used to handle Gateway events ([Event]).
type GatewayEventHandler interface {
	// EventType returns the [gateway.EventType] this [GatewayEventHandler] handles.
	EventType() gateway.EventType
	// HandleGatewayEvent handles the given [gateway.EventData].
	HandleGatewayEvent(client *Client, sequenceNumber int, shardID int, event gateway.EventData)
}

// NewGatewayEventHandler returns a new [GatewayEventHandler] for the given [gateway.EventType] and handler func.
func NewGatewayEventHandler[T gateway.EventData](eventType gateway.EventType, handleFunc func(client *Client, sequenceNumber int, shardID int, event T)) GatewayEventHandler {
	return &genericGatewayEventHandler[T]{eventType: eventType, handleFunc: handleFunc}
}

type genericGatewayEventHandler[T gateway.EventData] struct {
	eventType  gateway.EventType
	handleFunc func(client *Client, sequenceNumber int, shardID int, event T)
}

func (h *genericGatewayEventHandler[T]) EventType() gateway.EventType {
	return h.eventType
}

func (h *genericGatewayEventHandler[T]) HandleGatewayEvent(client *Client, sequenceNumber int, shardID int, event gateway.EventData) {
	if e, ok := event.(T); ok {
		h.handleFunc(client, sequenceNumber, shardID, e)
	}
}

// HTTPServerEventHandler is used to handle HTTP events ([Event]).
type HTTPServerEventHandler interface {
	// HandleHTTPEvent handles the given [httpserver.EventInteractionCreate].
	HandleHTTPEvent(client *Client, respondFunc httpserver.RespondFunc, event httpserver.EventInteractionCreate)
}

type eventManagerImpl struct {
	client *Client
	logger *slog.Logger
	// Fork: listeners are copied on write, so reading them takes no lock
	// and a listener may add or remove listeners (upstream deadlocked).
	// Events still reach listeners one at a time (dispatchMu) unless
	// WithConcurrentDispatch is set.
	eventListenerMu    sync.Mutex // serialises writers
	eventListeners     atomic.Pointer[[]EventListener]
	dispatchMu         sync.Mutex
	concurrent         bool
	asyncEventsEnabled bool
	gatewayHandlers    map[gateway.EventType]GatewayEventHandler
	httpServerHandler  HTTPServerEventHandler
}

func (e *eventManagerImpl) HandleGatewayEvent(gateway gateway.Gateway, eventType gateway.EventType, sequenceNumber int, event gateway.EventData) {
	if handler, ok := e.gatewayHandlers[eventType]; ok {
		handler.HandleGatewayEvent(e.client, sequenceNumber, gateway.ShardID(), event)
	} else {
		e.logger.Warn("no handler for Gateway event found", slog.Any("event_type", eventType))
	}
}

func (e *eventManagerImpl) HandleHTTPEvent(respondFunc httpserver.RespondFunc, event httpserver.EventInteractionCreate) {
	e.httpServerHandler.HandleHTTPEvent(e.client, respondFunc, event)
}

func (e *eventManagerImpl) DispatchEvent(event Event) {
	if !e.concurrent {
		e.dispatchMu.Lock()
		defer e.dispatchMu.Unlock()
	}
	defer func() {
		if r := recover(); r != nil {
			e.logger.Error("recovered from panic in event listener", slog.Any("arg", r), slog.String("stack", string(xdebug.Stack(3))))
			return
		}
	}()
	for _, listener := range *e.eventListeners.Load() {
		if e.asyncEventsEnabled {
			go func() {
				defer func() {
					if r := recover(); r != nil {
						e.logger.Error("recovered from panic in event listener", slog.Any("arg", r), slog.String("stack", string(xdebug.Stack(3))))
						return
					}
				}()
				listener.OnEvent(event)
			}()
			continue
		}
		listener.OnEvent(event)
	}
}

func (e *eventManagerImpl) AddEventListeners(listeners ...EventListener) {
	e.eventListenerMu.Lock()
	defer e.eventListenerMu.Unlock()
	old := *e.eventListeners.Load()
	next := make([]EventListener, 0, len(old)+len(listeners))
	next = append(append(next, old...), listeners...)
	e.eventListeners.Store(&next)
}

func (e *eventManagerImpl) RemoveEventListeners(listeners ...EventListener) {
	e.eventListenerMu.Lock()
	defer e.eventListenerMu.Unlock()
	next := append([]EventListener(nil), *e.eventListeners.Load()...)
	for _, listener := range listeners {
		for i, l := range next {
			if l == listener {
				next = append(next[:i], next[i+1:]...)
				break
			}
		}
	}
	e.eventListeners.Store(&next)
}
