// Package environment imports explicitly selected Bash inputs.
package environment

import (
	"context"
	"fmt"
	"mvdan.cc/sh/v3/syntax"
	"os"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
	"strings"
)

type Inputs struct {
	NoHost        bool
	Prefix        string
	Values, Files []string
}
type Env map[string]model.Variable

func (in Inputs) Load(ctx context.Context) (Env, error) {
	env := Env{}
	add := func(pair, origin, path string, line uint) error {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || !syntax.ValidName(name) {
			return fmt.Errorf("%s:%d: expected NAME=value", path, line)
		}
		env[name] = model.Variable{Name: name, Type: "string", IsExported: true, IsSet: true, Origin: origin, Confidence: "high", Result: model.Result{Location: model.Location{File: path, Line: line, Column: 1}, Value: value, Status: model.Resolved}}
		return nil
	}
	if !in.NoHost {
		for _, pair := range os.Environ() {
			if strings.HasPrefix(pair, in.Prefix) {
				_ = add(pair, model.Host, "<host>", 0)
			}
		}
	}
	for _, path := range in.Files {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s: expected regular file", path)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		data, err := parser.Read(ctx, path, f)
		f.Close()
		if err != nil {
			return nil, err
		}
		var i uint
		for line := range strings.SplitSeq(data, "\n") {
			i++
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			k, v, _ := strings.Cut(line, "=")
			if len(v) >= 2 && (v[0] == '"' || v[0] == 39) && v[len(v)-1] == v[0] {
				line = k + "=" + v[1:len(v)-1]
			}
			if err := add(line, model.User, path, i); err != nil {
				return nil, err
			}
		}
	}
	for _, pair := range in.Values {
		if err := add(pair, model.User, "--env", 0); err != nil {
			return nil, err
		}
	}
	return env, nil
}
