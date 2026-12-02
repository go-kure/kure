package stack

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/go-kure/kure/pkg/errors"
)

// Application represents a deployable application with a configuration.
type Application struct {
	Name      string
	Namespace string
	Config    ApplicationConfig
	// Delivery states how the delivery engine should treat this application's
	// objects. The zero value asks for nothing.
	Delivery DeliveryIntent
}

// DeliveryIntent is what an application asks of the engine that delivers its
// objects, stated without naming the engine. The workflow that renders the
// application maps it its own way: the Flux workflow sets Flux's per-object
// annotations (see the fluxcd package); a workflow with no mapping refuses a
// set intent rather than dropping it, and so does the Flux workflow's
// GenerateFromCluster, which walks the cluster itself and returns none of the
// application's objects.
type DeliveryIntent struct {
	// PruneProtection keeps the application's objects in the cluster when
	// they are removed from the source.
	PruneProtection bool
	// ForceReplace allows the application's objects to be deleted and
	// recreated when a change touches an immutable field.
	ForceReplace bool
}

// IsZero reports whether the intent asks for nothing.
func (d DeliveryIntent) IsZero() bool { return d == DeliveryIntent{} }

// ApplicationConfig describes the behaviour of specific application types.
//
// What Generate returns belongs to the caller from the moment it returns:
// the slice, every object it points to, and every map, slice and pointer
// those objects hold. kure writes to the objects (Bundle.Generate adds the
// bundle's labels and annotations an object lacks; the Flux integrator adds
// an application's delivery annotations), and a caller that holds the layout
// may write into any of it. An implementation therefore never returns an object, or anything
// inside one, that it keeps or has returned before: it builds each result
// fresh, or returns a deep copy of a cached one.
//
// Every call is independent of the earlier ones, failed ones included. A
// walk (layout.WalkCluster, layout.WalkClusterByPackage) calls Generate once
// for each application it renders, every workflow entry point that renders
// applications walks once, and nothing memoizes across calls. A walk in
// which one call fails returns no layout. kure never calls Generate
// concurrently; whether a config memoizes and whether it is safe for
// concurrent use are separate properties.
//
// The optional interfaces Validator, ContextApplicationConfig,
// layout.LayoutAugmenter and layout.LayoutIntentAugmenter are found by type
// assertion on the config itself. A wrapper that embeds the
// ApplicationConfig interface hides them, silently; one that embeds the
// concrete type, or forwards each of them, keeps them.
type ApplicationConfig interface {
	Generate(*Application) ([]*client.Object, error)
}

// ContextApplicationConfig is an optional interface for an ApplicationConfig
// that does work a caller may want to stop: a network call, a cache lookup, a
// render. Application.GenerateContext calls GenerateContext, with the
// caller's context, instead of Generate when the config implements it. A
// config that does not keeps working: it is called through Generate, and the
// context is checked before that call and not during it.
//
// GenerateContext follows every rule Generate does (see ApplicationConfig).
// A call that stopped on ctx returns an error that matches ctx.Err() under
// errors.Is.
type ContextApplicationConfig interface {
	GenerateContext(ctx context.Context, app *Application) ([]*client.Object, error)
}

// Validator is an optional interface that ApplicationConfig implementations
// can implement to validate their configuration before generation.
// If an ApplicationConfig also implements Validator, Application.Generate()
// calls Validate() automatically before calling Generate().
type Validator interface {
	Validate() error
}

// NewApplication constructs an Application with the provided parameters.
func NewApplication(name, namespace string, cfg ApplicationConfig) *Application {
	return &Application{Name: name, Namespace: namespace, Config: cfg}
}

// SetName updates the application name.
func (a *Application) SetName(name string) { a.Name = name }

// SetNamespace updates the target namespace.
func (a *Application) SetNamespace(ns string) { a.Namespace = ns }

// SetConfig replaces the application configuration.
func (a *Application) SetConfig(cfg ApplicationConfig) { a.Config = cfg }

// Generate returns the resources for this application.
// If the Config implements the Validator interface, Validate() is called
// before Generate(). A validation error stops generation immediately.
// Both run on every call: nothing is memoized, and no LayoutAugmenter runs
// (only a walk augments).
//
// Generate cannot be stopped. GenerateContext is the same call with a
// context.
func (a *Application) Generate() ([]*client.Object, error) {
	return a.GenerateContext(context.Background())
}

// GenerateContext is Generate that a caller can stop with ctx. It returns
// ctx.Err() before the first step when ctx is already done, and again before
// the config is called, after validation. A config that implements
// ContextApplicationConfig receives ctx and decides for itself where to stop;
// any other config runs to the end once called, so ctx does not interrupt it;
// if ctx is done by the time it returns without an error, GenerateContext
// returns ctx.Err() and none of the objects; an error of the config's own is
// returned as it is, with the objects beside it. With context.Background() the
// result is Generate's.
func (a *Application) GenerateContext(ctx context.Context) ([]*client.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.Config == nil {
		return nil, errors.NewValidationError("application.config", "nil", "Required", []string{"non-nil application config"})
	}

	if validator, ok := a.Config.(Validator); ok {
		if err := validator.Validate(); err != nil {
			return nil, errors.Wrapf(err,
				"validation failed for application %q in namespace %q",
				a.Name, a.Namespace)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var objs []*client.Object
	var err error
	if cc, ok := a.Config.(ContextApplicationConfig); ok {
		objs, err = cc.GenerateContext(ctx, a)
	} else {
		objs, err = a.Config.Generate(a)
	}
	if err != nil {
		return objs, err
	}
	// A config that took no context ran to its end. A context that went done
	// meanwhile is reported now, with none of what the config built.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	return objs, nil
}
