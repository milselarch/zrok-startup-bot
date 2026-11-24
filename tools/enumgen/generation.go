package main

// This file contains the generic enum-helper generation logic. It knows
// nothing about zrok or this project: everything project-specific (which
// packages, which types, which output file) is supplied through a config value
// by config.go.

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/constant"
	"go/format"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// typeTarget describes one enum-like string type to generate helpers for.
type typeTarget struct {
	TypeName string // name of the defined string type inside the package
	Prefix   string // optional: base name of the generated helpers (defaults to TypeName)
	Plural   string // optional: base name of the value-list helper (defaults to Prefix+"s")
	Label    string // optional: qualified name used in generated comments (defaults to pkg.TypeName)
}

// packageTarget groups the enum-like types declared by a single Go package.
type packageTarget struct {
	Path  string       // package path handed to go/packages (import path or ./relative pattern)
	Types []typeTarget // the types to generate helpers for
}

// config describes a single generation run.
type config struct {
	OutputFile string          // file to write
	OutputPkg  string          // package clause of the generated file
	Packages   []packageTarget // packages to inspect
}

// validator is one resolved type, ready to be rendered.
type validator struct {
	Prefix string
	Plural string
	Label  string
	Values []string
}

// loadedPackage is a type-checked package plus the validators derived from it.
type loadedPackage struct {
	path       string
	validators []validator
}

// run generates the helpers described by cfg. args are the command line
// arguments and may override parts of cfg.
func run(cfg config, args []string) error {
	cfg, err := parseFlags(cfg, args)
	if err != nil {
		return err
	}
	if err := validateConfig(cfg); err != nil {
		return err
	}

	loaded, err := gather(cfg.Packages)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	writeHeader(&buf, cfg.OutputPkg, loaded)

	summaries := make([]string, 0, len(loaded))
	for _, p := range loaded {
		for _, v := range p.validators {
			writeValidators(&buf, v)
			summaries = append(summaries, fmt.Sprintf("%s: %d values", v.Label, len(v.Values)))
		}
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return fmt.Errorf("formatting generated code: %w", err)
	}

	changed, err := writeFile(cfg.OutputFile, src)
	if err != nil {
		return err
	}
	if changed {
		fmt.Printf("enumgen: wrote %s\n", cfg.OutputFile)
	} else {
		fmt.Printf("enumgen: %s is up to date\n", cfg.OutputFile)
	}
	fmt.Println("enumgen:", strings.Join(summaries, "; "))
	return nil
}

// parseFlags starts from cfg and lets the command line adjust or replace it.
func parseFlags(cfg config, args []string) (config, error) {
	var targets targetFlag
	fs := flag.NewFlagSet("enumgen", flag.ContinueOnError)
	outFile := fs.String("out", cfg.OutputFile, "path of the generated file")
	outPkg := fs.String("pkg", cfg.OutputPkg, "package clause of the generated file")
	fs.Var(&targets, "target",
		"package to inspect, as `path=Type[,Type...]`; repeatable, replaces the built-in configuration")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if fs.NArg() > 0 {
		return config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}

	cfg.OutputFile = *outFile
	cfg.OutputPkg = *outPkg
	if len(targets) > 0 {
		cfg.Packages = targets
	}
	return cfg, nil
}

// targetFlag implements flag.Value for repeated -target flags.
type targetFlag []packageTarget

func (f *targetFlag) String() string {
	parts := make([]string, 0, len(*f))
	for _, t := range *f {
		names := make([]string, 0, len(t.Types))
		for _, tt := range t.Types {
			names = append(names, tt.TypeName)
		}
		parts = append(parts, t.Path+"="+strings.Join(names, ","))
	}
	return strings.Join(parts, " ")
}

func (f *targetFlag) Set(value string) error {
	path, list, ok := strings.Cut(value, "=")
	path = strings.TrimSpace(path)
	if !ok || path == "" {
		return fmt.Errorf("target %q must be of the form path=Type[,Type...]", value)
	}
	var types []typeTarget
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		types = append(types, typeTarget{TypeName: name})
	}
	if len(types) == 0 {
		return fmt.Errorf("target %q lists no type names", value)
	}
	*f = append(*f, packageTarget{Path: path, Types: types})
	return nil
}

func validateConfig(cfg config) error {
	if cfg.OutputFile == "" {
		return errors.New("no output file configured")
	}
	if cfg.OutputPkg == "" {
		return errors.New("no output package configured")
	}
	if len(cfg.Packages) == 0 {
		return errors.New("no packages configured")
	}
	for _, p := range cfg.Packages {
		if strings.TrimSpace(p.Path) == "" {
			return errors.New("package entry has an empty path")
		}
		if len(p.Types) == 0 {
			return fmt.Errorf("package %s has no types configured", p.Path)
		}
		for _, t := range p.Types {
			if strings.TrimSpace(t.TypeName) == "" {
				return fmt.Errorf("package %s has a type entry with an empty name", p.Path)
			}
		}
	}
	return nil
}

// gather type checks every configured package and resolves a validator for
// each configured type, guarding against generated-name collisions.
func gather(targets []packageTarget) ([]loadedPackage, error) {
	loaded := make([]loadedPackage, 0, len(targets))
	seen := make(map[string]string) // generated function name -> qualified type
	claim := func(fn, label string) error {
		if other, ok := seen[fn]; ok {
			return fmt.Errorf("%s and %s would both generate %s; set a distinct Prefix/Plural on one of them", other, label, fn)
		}
		seen[fn] = label
		return nil
	}

	for _, target := range targets {
		pkg, err := loadPackage(target.Path)
		if err != nil {
			return nil, err
		}
		entry := loadedPackage{path: target.Path}
		for _, t := range target.Types {
			v, err := collect(pkg, t)
			if err != nil {
				return nil, err
			}
			if err := claim("IsValid"+v.Prefix, v.Label); err != nil {
				return nil, err
			}
			if err := claim("Valid"+v.Plural, v.Label); err != nil {
				return nil, err
			}
			entry.validators = append(entry.validators, v)
		}
		loaded = append(loaded, entry)
	}
	return loaded, nil
}

// loadPackage type checks a single package (module-aware, via go/packages).
func loadPackage(path string) (*types.Package, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedImports | packages.NeedDeps,
	}
	pkgs, err := packages.Load(cfg, path)
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", path, err)
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("package %s not found", path)
	}
	if len(pkgs) > 1 {
		return nil, fmt.Errorf("package pattern %s matched %d packages; configure one package at a time", path, len(pkgs))
	}
	pkg := pkgs[0]
	if len(pkg.Errors) > 0 {
		msgs := make([]string, 0, len(pkg.Errors))
		for _, e := range pkg.Errors {
			msgs = append(msgs, e.Error())
		}
		return nil, fmt.Errorf("loading %s: %s", path, strings.Join(msgs, "; "))
	}
	if pkg.Types == nil {
		return nil, fmt.Errorf("no type information for %s", path)
	}
	return pkg.Types, nil
}

// collect finds the target type in pkg and returns the values of every
// constant declared with that type, sorted and deduplicated.
func collect(pkg *types.Package, t typeTarget) (validator, error) {
	v := validator{
		Prefix: t.Prefix,
		Plural: t.Plural,
		Label:  t.Label,
	}
	if v.Prefix == "" {
		v.Prefix = t.TypeName
	}
	if v.Plural == "" {
		v.Plural = v.Prefix + "s"
	}
	if v.Label == "" {
		v.Label = pkg.Name() + "." + t.TypeName
	}

	obj := pkg.Scope().Lookup(t.TypeName)
	if obj == nil {
		return v, fmt.Errorf("%s has no type named %s", pkg.Path(), t.TypeName)
	}
	named, ok := obj.Type().(*types.Named)
	if !ok {
		return v, fmt.Errorf("%s is not a defined type", v.Label)
	}
	underlying, ok := named.Underlying().(*types.Basic)
	if !ok || underlying.Info()&types.IsString == 0 {
		return v, fmt.Errorf("%s is not a string-based type", v.Label)
	}

	var values []string
	for _, name := range pkg.Scope().Names() {
		cnst, ok := pkg.Scope().Lookup(name).(*types.Const)
		if !ok || !types.Identical(cnst.Type(), named) {
			continue
		}
		val := cnst.Val()
		if val == nil || val.Kind() != constant.String {
			return v, fmt.Errorf("constant %s.%s does not hold a string value", pkg.Path(), name)
		}
		values = append(values, constant.StringVal(val))
	}
	if len(values) == 0 {
		return v, fmt.Errorf("no constants of type %s found in %s", v.Label, pkg.Path())
	}

	slices.Sort(values)
	v.Values = slices.Compact(values)
	return v, nil
}

// writeFile writes src to path, creating the parent directory if needed, and
// reports whether the file actually changed.
func writeFile(path string, src []byte) (bool, error) {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, src) {
		return false, nil
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return false, fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return false, fmt.Errorf("writing %s: %w", path, err)
	}
	return true, nil
}

func writeHeader(buf *bytes.Buffer, outputPkg string, loaded []loadedPackage) {
	fmt.Fprintf(buf, "// Code generated by tools/enumgen; DO NOT EDIT.\n")
	fmt.Fprintf(buf, "// Sources of truth:\n")
	for _, p := range loaded {
		labels := make([]string, 0, len(p.validators))
		for _, v := range p.validators {
			labels = append(labels, v.Label)
		}
		fmt.Fprintf(buf, "//   - %s (%s)\n", p.path, strings.Join(labels, ", "))
	}
	fmt.Fprintf(buf, "// Regenerate with: go generate ./...\n\n")
	fmt.Fprintf(buf, "package %s\n\n", outputPkg)
}

func writeValidators(buf *bytes.Buffer, v validator) {
	isValid := "IsValid" + v.Prefix
	validValues := "Valid" + v.Plural

	fmt.Fprintf(buf, "// %s reports whether value is one of the constants declared with type %s.\n", isValid, v.Label)
	fmt.Fprintf(buf, "func %s(value string) bool {\n", isValid)
	fmt.Fprintf(buf, "\tswitch value {\n")
	for _, value := range v.Values {
		fmt.Fprintf(buf, "\tcase %q:\n\t\treturn true\n", value)
	}
	fmt.Fprintf(buf, "\tdefault:\n\t\treturn false\n\t}\n}\n\n")

	fmt.Fprintf(buf, "// %s returns every constant value declared with type %s, sorted alphabetically.\n", validValues, v.Label)
	fmt.Fprintf(buf, "func %s() []string {\n", validValues)
	fmt.Fprintf(buf, "\treturn []string{\n")
	for _, value := range v.Values {
		fmt.Fprintf(buf, "\t\t%q,\n", value)
	}
	fmt.Fprintf(buf, "\t}\n}\n\n")
}
