// Package customjs runs custom indicators, the user's JavaScript files in custom/, in an embedded
// pure-Go JavaScript interpreter (goja), so server-side features (alerts, scan, the backtest API) can
// use them without Node. It is the server half of what quant-terminal/server.js does with import()
// and registerIndicator; the browser still loads the same files from /custom/ for charting.
//
// # Loading a file
//
// The files are ES modules (`export default { name, calc(bars, p, ta) { ... } }`) and goja only runs
// scripts, so each file is first converted to CommonJS by esbuild's Transform API (pure Go). A real
// parser handles every module form (export default, named exports, import, a comment or string that
// happens to say "export default") and reports syntax errors with a line and column; a text rewrite of
// `export default` would not. CommonJS files (`module.exports = {...}`) load as they are. The result
// runs in strict mode, as an ES module does in Node. A relative import (`import x from "./lib.js"`)
// loads that file the same way; any other import fails with "Cannot find module".
//
// The module's default export becomes the indicator, as server.js does it: `{ ...mod.default, id }`,
// checked and registered by ta.RegisterSpec (the same wording as the Node app for every problem).
//
// # Running calc
//
// calc gets bars as plain JS objects ({ time, open, high, low, close, volume }), the params as a JS
// object and a `ta` object with the helpers of the JS one (indicators.js `export const ta`), backed by
// the Go implementations in internal/ta. Its result is exported to plain Go values and converted by
// ta.ResultFromRaw.
//
// A goja runtime is single-threaded, so each indicator keeps a pool of runtimes, each with its own
// instance of the module: concurrent callers each take one (up to PoolSize, then they wait), and an
// idle one is reused. Every run of user code (loading the module, one calc call) is stopped after
// Timeout, so an endless loop can't hang the server; a runtime that was stopped, or that panicked, is
// thrown away rather than reused.
package customjs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/evanw/esbuild/pkg/api"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

var (
	// Timeout bounds every run of user code: loading a module, or one calc call. Node has no limit (an
	// endless loop there hangs the server); here the run stops with an error.
	Timeout = 10 * time.Second
	// PoolSize is how many runtimes one indicator may run at once. More concurrent callers wait (up to
	// Timeout) for one to come free.
	PoolSize = max(4, runtime.GOMAXPROCS(0))
	// maxCallStack is the deepest JS call stack allowed, so endless recursion fails like it does in V8.
	maxCallStack = 10000
)

// IDFor is the indicator id of a custom file: custom:<file without .js>.
func IDFor(file string) string { return "custom:" + strings.TrimSuffix(file, ".js") }

// Load reads a custom indicator file and returns its definition as a ta.Spec with the given id: the
// module's default export plus id, calc wrapped as a ta.RawCalcFunc. It does not check or register it.
func Load(path, id string) (ta.Spec, error) {
	code, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadSource(path, id, string(code))
}

// LoadSource is Load for code already in memory; path names the file in messages and anchors relative
// imports.
func LoadSource(path, id, code string) (ta.Spec, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	m := &module{path: abs, id: id, progs: map[string]*goja.Program{}}
	prog, err := m.compile(abs, code)
	if err != nil {
		return nil, err
	}
	m.prog = prog
	m.pool = &pool{m: m, sem: make(chan struct{}, PoolSize)}
	rt, err := m.newRuntime()
	if err != nil {
		return nil, err
	}
	spec, err := rt.spec()
	if err != nil {
		return nil, err
	}
	m.pool.idle = append(m.pool.idle, rt)
	if ins, ok := spec["inputs"].([]any); ok {
		for _, in := range ins {
			obj, _ := in.(map[string]any)
			if k, ok := obj["key"].(string); ok {
				m.inputKeys = append(m.inputKeys, k)
			}
		}
	}
	if rt.calcFn != nil {
		spec["calc"] = ta.RawCalcFunc(m.pool.calc)
	}
	return spec, nil
}

// Register loads a custom file and registers it as indicator id with ta.RegisterSpec.
func Register(path, id string) (ta.Def, error) {
	spec, err := Load(path, id)
	if err != nil {
		return ta.Def{}, err
	}
	return ta.RegisterSpec(spec)
}

// ---------- module: one loaded file ----------

type module struct {
	path string // absolute path of the indicator file
	id   string
	prog *goja.Program
	pool *pool
	// inputKeys are the inputs' keys in order, for the params object.
	inputKeys []string

	mu    sync.Mutex
	progs map[string]*goja.Program // relative imports, by absolute path
}

// compile turns a file's code into a program that evaluates to function(exports, require, module,
// __filename, __dirname).
func (m *module) compile(path, code string) (*goja.Program, error) {
	r := api.Transform(code, api.TransformOptions{
		Loader:     api.LoaderJS,
		Format:     api.FormatCommonJS,
		Target:     api.ESNext,
		Sourcefile: filepath.Base(path),
		LogLevel:   api.LogLevelSilent,
		// goja runs ES2022 and more, except async generators; let esbuild rewrite those.
		Supported: map[string]bool{"async-generator": false, "for-await": false},
	})
	if len(r.Errors) > 0 {
		e := r.Errors[0]
		msg := e.Text
		if e.Location != nil {
			msg += fmt.Sprintf(" (line %d, column %d)", e.Location.Line, e.Location.Column+1)
		}
		return nil, errors.New(msg)
	}
	// One line for the wrapper, so line numbers in goja's messages stay those of the transformed code.
	src := "(function (exports, require, module, __filename, __dirname) {" + string(r.Code) + "\n})"
	prog, err := goja.Compile(path, src, true)
	if err != nil {
		var se *goja.CompilerSyntaxError
		if errors.As(err, &se) {
			return nil, errors.New(se.Message)
		}
		return nil, err
	}
	return prog, nil
}

// imported returns the compiled program of a relative import, compiling it once.
func (m *module) imported(path string) (*goja.Program, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.progs[path]; ok {
		return p, nil
	}
	code, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("Cannot find module '%s' imported from %s", path, m.path)
	}
	p, err := m.compile(path, string(code))
	if err != nil {
		return nil, err
	}
	m.progs[path] = p
	return p, nil
}

// ---------- the runtime pool ----------

type pool struct {
	m   *module
	sem chan struct{} // one token per runtime in use

	mu   sync.Mutex
	idle []*jsRuntime
}

var errBusy = errors.New("calc() is still running for other charts; try again")

func (p *pool) get() (*jsRuntime, error) {
	select {
	case p.sem <- struct{}{}:
	default:
		t := time.NewTimer(Timeout)
		select {
		case p.sem <- struct{}{}:
			t.Stop()
		case <-t.C:
			return nil, errBusy
		}
	}
	p.mu.Lock()
	if n := len(p.idle); n > 0 {
		rt := p.idle[n-1]
		p.idle = p.idle[:n-1]
		p.mu.Unlock()
		return rt, nil
	}
	p.mu.Unlock()
	rt, err := p.m.newRuntime()
	if err != nil {
		<-p.sem
		return nil, err
	}
	return rt, nil
}

func (p *pool) put(rt *jsRuntime) {
	if !rt.broken {
		p.mu.Lock()
		p.idle = append(p.idle, rt)
		p.mu.Unlock()
	}
	<-p.sem
}

// calc is the indicator's ta.RawCalcFunc.
func (p *pool) calc(bars []series.Candle, params ta.Params) (any, error) {
	rt, err := p.get()
	if err != nil {
		return nil, err
	}
	defer p.put(rt)
	return rt.calc(bars, params)
}

// ---------- one runtime ----------

type jsRuntime struct {
	m      *module
	vm     *goja.Runtime
	ta     *goja.Object
	this   *goja.Object // { ...mod.default, id }: calc runs as its method, as in Node
	calcFn goja.Callable
	broken bool // stopped or panicked: not reused
	cache  map[string]goja.Value
	// step is the interval in seconds of the bars the running calc was given, 0 when it isn't known, and bars
	// how many they are.
	step int64
	bars int
}

// timeout is the interrupt value of a run that took too long.
type timeout struct{ what string }

func (t timeout) Error() string {
	return fmt.Sprintf("%s ran for more than %s and was stopped (an endless loop?)", t.what, Timeout)
}

func (m *module) newRuntime() (rt *jsRuntime, err error) {
	vm := goja.New()
	vm.SetMaxCallStackSize(maxCallStack)
	rt = &jsRuntime{m: m, vm: vm, cache: map[string]goja.Value{}}
	rt.ta = rt.newTA()
	installConsole(vm, filepath.Base(m.path))
	err = rt.guard("the file", func() error {
		exports, err := rt.run(m.prog, m.path)
		if err != nil {
			return err
		}
		def := exports
		if o, ok := exports.(*goja.Object); ok && o.Get("__esModule") != nil && o.Get("__esModule").ToBoolean() {
			def = o.Get("default") // an ES module: its default export
		}
		spread, err := vm.RunString("(def, id) => ({ ...def, id })")
		if err != nil {
			return err
		}
		f, _ := goja.AssertFunction(spread)
		v, err := f(goja.Undefined(), nilToUndefined(def), vm.ToValue(m.id))
		if err != nil {
			return err
		}
		rt.this = v.(*goja.Object)
		rt.calcFn, _ = goja.AssertFunction(rt.this.Get("calc"))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rt, nil
}

// run evaluates a compiled file and returns its module.exports.
func (rt *jsRuntime) run(prog *goja.Program, path string) (goja.Value, error) {
	vm := rt.vm
	wrapper, err := vm.RunProgram(prog)
	if err != nil {
		return nil, err
	}
	fn, _ := goja.AssertFunction(wrapper)
	exports := vm.NewObject()
	mod := vm.NewObject()
	mod.Set("exports", exports)
	dir := filepath.Dir(path)
	require := func(call goja.FunctionCall) goja.Value {
		return rt.require(call.Argument(0).String(), dir)
	}
	if _, err := fn(exports, exports, vm.ToValue(require), mod, vm.ToValue(path), vm.ToValue(dir)); err != nil {
		return nil, err
	}
	return mod.Get("exports"), nil
}

// require loads a relative import (once per runtime); anything else isn't there without Node.
func (rt *jsRuntime) require(spec, dir string) goja.Value {
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") && !strings.HasPrefix(spec, "/") {
		panic(rt.vm.NewGoError(fmt.Errorf("Cannot find module '%s' imported from %s: custom indicators run without Node, so only files next to them can be imported", spec, rt.m.path)))
	}
	path := spec
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, spec)
	}
	if v, ok := rt.cache[path]; ok {
		return v
	}
	prog, err := rt.m.imported(path)
	if err != nil {
		panic(rt.vm.NewGoError(err))
	}
	v, err := rt.run(prog, path)
	if err != nil {
		panic(err) // a JS exception: rethrown into the importing module as it is
	}
	rt.cache[path] = v
	return v
}

// spec exports the definition for ta.RegisterSpec: plain Go values, calc left for the caller to set.
func (rt *jsRuntime) spec() (spec ta.Spec, err error) {
	err = rt.guard("the file", func() error {
		v := rt.this.Export()
		spec, _ = v.(map[string]any)
		if spec == nil {
			spec = ta.Spec{}
		}
		if rt.calcFn != nil {
			delete(spec, "calc")
		}
		return nil
	})
	return spec, err
}

// calc runs the indicator once and exports its result, which is the caller's: the runtime goes back to the
// pool and may run again while it is read.
func (rt *jsRuntime) calc(bars []series.Candle, p ta.Params) (res any, err error) {
	if rt.calcFn == nil {
		return nil, errors.New("calc is not a function")
	}
	err = rt.guard("calc()", func() error {
		b := rt.barsJS(bars)
		pv := rt.paramsJS(p.Inputs())
		rt.step, rt.bars = p.Step(), len(bars)
		rt.ta.Set("interval", goja.Undefined())
		if rt.step > 0 {
			rt.ta.Set("interval", rt.step)
		}
		v, err := rt.calcFn(rt.this, b, pv, rt.ta)
		if err != nil {
			return err
		}
		res = detach(v.Export(), map[uintptr]bool{})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// guard runs f with the Timeout interrupt armed, turning JS exceptions into errors carrying the JS
// message (e.message, as the Node app shows it) and Go panics into errors.
func (rt *jsRuntime) guard(what string, f func() error) (err error) {
	done := make(chan struct{})
	fired := false
	timer := time.AfterFunc(Timeout, func() {
		defer close(done)
		fired = true
		rt.vm.Interrupt(timeout{what})
	})
	defer func() {
		if !timer.Stop() {
			<-done // the interrupt is being or has been set: wait so ClearInterrupt comes after it
		}
		rt.vm.ClearInterrupt()
		if r := recover(); r != nil {
			rt.broken = true
			err = panicError(r)
		}
		if fired {
			rt.broken = true
		}
	}()
	if err := f(); err != nil {
		return rt.jsError(err)
	}
	return nil
}

// jsError gives a JS failure the message the Node app would show (e.message).
func (rt *jsRuntime) jsError(err error) error {
	var ie *goja.InterruptedError
	if errors.As(err, &ie) {
		rt.broken = true
		if t, ok := ie.Value().(timeout); ok {
			return t
		}
		return errors.New(fmt.Sprint(ie.Value()))
	}
	var so *goja.StackOverflowError
	if errors.As(err, &so) {
		rt.broken = true
		return errors.New("Maximum call stack size exceeded")
	}
	var ex *goja.Exception
	if errors.As(err, &ex) {
		return errors.New(messageOf(ex.Value()))
	}
	return err
}

// messageOf is String(e.message) for a thrown value: "undefined" for anything without a message.
func messageOf(v goja.Value) string {
	o, ok := v.(*goja.Object)
	if !ok {
		return "undefined"
	}
	m := o.Get("message")
	if m == nil {
		return "undefined"
	}
	msg := m.String()
	// The most common TypeError in V8's words, which is what the Node app shows.
	if s := readPropRe.FindStringSubmatch(msg); s != nil {
		ing := map[string]string{"read": "reading", "set": "setting"}[s[1]]
		return fmt.Sprintf("Cannot %s properties of %s (%s '%s')", s[1], s[3], ing, s[2])
	}
	return msg
}

// goja: Cannot read property 'x' of undefined. V8: Cannot read properties of undefined (reading 'x').
var readPropRe = regexp.MustCompile(`^Cannot (read|set) property '(.*)' of (undefined|null)$`)

func panicError(r any) error {
	switch x := r.(type) {
	case error:
		return x
	case *goja.Object:
		return errors.New(messageOf(x))
	}
	return fmt.Errorf("%v", r)
}

func nilToUndefined(v goja.Value) goja.Value {
	if v == nil {
		return goja.Undefined()
	}
	return v
}

var (
	consoleMu  sync.RWMutex
	consoleOut io.Writer = os.Stdout
	consoleErr io.Writer = os.Stderr
)

// SetConsole sets where custom indicators' console output goes: log, info and debug to out, warn
// and error to errOut. The app keeps stdout and stderr; tradecraft-cli's MCP server sends both to
// stderr, since its stdout carries the protocol. It applies to indicators already loaded too.
func SetConsole(out, errOut io.Writer) {
	consoleMu.Lock()
	consoleOut, consoleErr = out, errOut
	consoleMu.Unlock()
}

// installConsole gives the module console.log and friends, printed like Node prints them: log, info
// and debug to stdout, warn and error to stderr (or where SetConsole says).
func installConsole(vm *goja.Runtime, file string) {
	c := vm.NewObject()
	out := func(toErr bool) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			parts := make([]string, len(call.Arguments))
			for i, a := range call.Arguments {
				parts[i] = a.String()
			}
			consoleMu.RLock()
			w := consoleOut
			if toErr {
				w = consoleErr
			}
			fmt.Fprintf(w, "[%s] %s\n", file, strings.Join(parts, " "))
			consoleMu.RUnlock()
			return goja.Undefined()
		}
	}
	for _, k := range []string{"log", "info", "debug"} {
		c.Set(k, out(false))
	}
	for _, k := range []string{"warn", "error"} {
		c.Set(k, out(true))
	}
	vm.Set("console", c)
}
