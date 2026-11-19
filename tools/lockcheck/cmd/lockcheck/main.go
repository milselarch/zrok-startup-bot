package main

import (
	"github.com/milselarch/zrok-startup-bot/tools/lockcheck"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() { singlechecker.Main(lockcheck.Analyzer) }
