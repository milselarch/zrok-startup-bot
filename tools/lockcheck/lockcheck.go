// Package lockcheck reports calls that may re-acquire a sync.Mutex/RWMutex
// the caller already holds (self-deadlock).
package lockcheck

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

var Analyzer = &analysis.Analyzer{
	Name:      "lockcheck",
	Doc:       "reports calls to functions that may acquire a lock the caller already holds",
	Run:       run,
	FactTypes: []analysis.Fact{new(acquiresFact)},
}

// acquiresFact lists the locks a function may acquire, directly or transitively.
type acquiresFact struct{ Locks []string }

func (*acquiresFact) AFact()           {}
func (f *acquiresFact) String() string { return "acquires(" + strings.Join(f.Locks, ", ") + ")" }

var (
	lockMethods = map[string]bool{
		"(*sync.Mutex).Lock": true, "(*sync.RWMutex).Lock": true, "(*sync.RWMutex).RLock": true,
	}
	unlockMethods = map[string]bool{
		"(*sync.Mutex).Unlock": true, "(*sync.RWMutex).Unlock": true, "(*sync.RWMutex).RUnlock": true,
	}
)

const (
	evLock = iota
	evUnlock
	evCall
)

type event struct {
	kind     int
	pos      token.Pos
	key      string        // evLock / evUnlock
	call     *ast.CallExpr // evCall
	callee   *unit         // evCall: same-package callee
	ext      *types.Func   // evCall: other-package callee
	deferred bool
}

// unit is one function body (FuncDecl or FuncLit).
type unit struct {
	body     *ast.BlockStmt
	fn       *types.Func // nil for func literals
	events   []event
	acquires map[string]bool
}

type checker struct {
	pass      *analysis.Pass
	units     []*unit
	declUnits map[*types.Func]*unit
	litUnits  map[*ast.FuncLit]*unit
	varLits   map[*types.Var]*ast.FuncLit
}

func run(pass *analysis.Pass) (any, error) {
	c := &checker{
		pass:      pass,
		declUnits: map[*types.Func]*unit{},
		litUnits:  map[*ast.FuncLit]*unit{},
		varLits:   map[*types.Var]*ast.FuncLit{},
	}
	c.collectUnits()
	for _, u := range c.units {
		c.scan(u)
	}
	c.propagate()
	c.exportFacts()
	for _, u := range c.units {
		c.check(u)
	}
	return nil, nil
}

func (c *checker) newUnit(body *ast.BlockStmt, fn *types.Func) *unit {
	u := &unit{body: body, fn: fn, acquires: map[string]bool{}}
	c.units = append(c.units, u)
	return u
}

func (c *checker) collectUnits() {
	info := c.pass.TypesInfo
	bindLit := func(lhs ast.Expr, rhs ast.Expr) {
		lit, ok := ast.Unparen(rhs).(*ast.FuncLit)
		id, ok2 := lhs.(*ast.Ident)
		if !ok || !ok2 {
			return
		}
		if v, ok := info.ObjectOf(id).(*types.Var); ok {
			c.varLits[v] = lit
		}
	}
	for _, file := range c.pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Body == nil {
					return false
				}
				fn, _ := info.Defs[n.Name].(*types.Func)
				u := c.newUnit(n.Body, fn)
				if fn != nil {
					c.declUnits[fn] = u
				}
			case *ast.FuncLit:
				c.litUnits[n] = c.newUnit(n.Body, nil)
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for i := range n.Rhs {
						bindLit(n.Lhs[i], n.Rhs[i])
					}
				}
			case *ast.ValueSpec:
				if len(n.Names) == len(n.Values) {
					for i := range n.Values {
						bindLit(n.Names[i], n.Values[i])
					}
				}
			}
			return true
		})
	}
}

// scan records lock/unlock/call events in source order, without descending
// into nested func literals (they are separate units).
func (c *checker) scan(u *unit) {
	goCalls := map[*ast.CallExpr]bool{}
	deferred := map[*ast.CallExpr]bool{}
	ast.Inspect(u.body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.GoStmt:
			goCalls[n.Call] = true // runs on another goroutine; can't self-deadlock
		case *ast.DeferStmt:
			deferred[n.Call] = true
		case *ast.CallExpr:
			if goCalls[n] {
				return true
			}
			if key, kind, ok := c.lockOp(n); ok {
				if kind == evLock && !deferred[n] {
					u.acquires[key] = true
				}
				u.events = append(u.events, event{kind: kind, pos: n.Pos(), key: key, deferred: deferred[n]})
				return true
			}
			callee, ext := c.resolve(n)
			if callee != nil || ext != nil {
				u.events = append(u.events, event{
					kind: evCall, pos: n.Pos(), call: n, callee: callee, ext: ext, deferred: deferred[n],
				})
			}
		}
		return true
	})
}

func (c *checker) lockOp(call *ast.CallExpr) (key string, kind int, ok bool) {
	fn, _ := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
	if fn == nil {
		return "", 0, false
	}
	switch name := fn.FullName(); {
	case lockMethods[name]:
		kind = evLock
	case unlockMethods[name]:
		kind = evUnlock
	default:
		return "", 0, false
	}
	sel, isSel := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !isSel {
		return "", 0, false
	}
	key, ok = lockKey(c.pass.TypesInfo, sel.X)
	return key, kind, ok
}

// lockKey identifies a lock by struct field (Type.field) or package-level var.
func lockKey(info *types.Info, expr ast.Expr) (string, bool) {
	switch e := ast.Unparen(expr).(type) {
	case *ast.SelectorExpr:
		if sel, ok := info.Selections[e]; ok {
			if sel.Kind() != types.FieldVal {
				return "", false
			}
			t := types.Unalias(sel.Recv())
			if p, ok := t.(*types.Pointer); ok {
				t = types.Unalias(p.Elem())
			}
			named, ok := t.(*types.Named)
			if !ok {
				return "", false
			}
			obj := named.Origin().Obj()
			if obj.Pkg() == nil {
				return "", false
			}
			return fmt.Sprintf("%s.%s.%s", obj.Pkg().Path(), obj.Name(), e.Sel.Name), true
		}
		return pkgVarKey(info.Uses[e.Sel])
	case *ast.Ident:
		return pkgVarKey(info.Uses[e])
	}
	return "", false
}

func pkgVarKey(obj types.Object) (string, bool) {
	v, ok := obj.(*types.Var)
	if !ok || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() {
		return "", false
	}
	return v.Pkg().Path() + "." + v.Name(), true
}

func (c *checker) resolve(call *ast.CallExpr) (*unit, *types.Func) {
	info := c.pass.TypesInfo
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.FuncLit:
		return c.litUnits[fun], nil
	case *ast.Ident:
		if v, ok := info.Uses[fun].(*types.Var); ok {
			if lit := c.varLits[v]; lit != nil {
				return c.litUnits[lit], nil
			}
			return nil, nil
		}
	}
	fn := typeutil.StaticCallee(info, call)
	if fn == nil {
		return nil, nil // interface/dynamic call: unknown
	}
	fn = fn.Origin()
	if u := c.declUnits[fn]; u != nil {
		return u, nil
	}
	if fn.Pkg() != nil && fn.Pkg() != c.pass.Pkg {
		return nil, fn
	}
	return nil, nil
}

func (c *checker) acquiresOf(e event) []string {
	if e.callee != nil {
		return sortedKeys(e.callee.acquires)
	}
	if e.ext != nil {
		var f acquiresFact
		if c.pass.ImportObjectFact(e.ext, &f) {
			return f.Locks
		}
	}
	return nil
}

// propagate computes transitive acquires to a fixed point.
func (c *checker) propagate() {
	for changed := true; changed; {
		changed = false
		for _, u := range c.units {
			for _, e := range u.events {
				if e.kind != evCall {
					continue
				}
				for _, k := range c.acquiresOf(e) {
					if !u.acquires[k] {
						u.acquires[k] = true
						changed = true
					}
				}
			}
		}
	}
}

func (c *checker) exportFacts() {
	for _, u := range c.units {
		if u.fn != nil && len(u.acquires) > 0 {
			c.pass.ExportObjectFact(u.fn, &acquiresFact{Locks: sortedKeys(u.acquires)})
		}
	}
}

func (c *checker) check(u *unit) {
	held := map[string]token.Pos{}
	for _, e := range u.events {
		switch e.kind {
		case evLock:
			if e.deferred {
				continue
			}
			if p, ok := held[e.key]; ok {
				c.pass.Reportf(e.pos, "%s locked again while already held (locked at %s)",
					short(e.key), c.where(p))
				continue
			}
			held[e.key] = e.pos
		case evUnlock:
			if !e.deferred {
				delete(held, e.key)
			}
		case evCall:
			if e.deferred || len(held) == 0 {
				continue
			}
			for _, k := range c.acquiresOf(e) {
				if p, ok := held[k]; ok {
					c.pass.Reportf(e.pos, "call to %s may acquire %s, already held (locked at %s)",
						types.ExprString(e.call.Fun), short(k), c.where(p))
				}
			}
		}
	}
}

func (c *checker) where(p token.Pos) string {
	pos := c.pass.Fset.Position(p)
	return fmt.Sprintf("%s:%d", filepath.Base(pos.Filename), pos.Line)
}

func short(key string) string { return key[strings.LastIndex(key, "/")+1:] }

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
