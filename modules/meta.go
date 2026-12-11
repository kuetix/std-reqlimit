package modules

import (
	"github.com/kuetix/engine/boot"
	"github.com/kuetix/engine/engine/domain/interfaces"
)

func init() {
	boot.AddMetaFunctionCache(map[string]map[string]map[string]interfaces.FunctionMetadata{
		"reqlimit": {
			"limiter": {
				"Admit": {
					GoModule:    "github.com/kuetix/reqlimit",
					ModulePath:  "modules",
					FilePath:    "modules/reqlimit/transitions/limiter.go",
					Namespace:   "reqlimit",
					Class:       "limiter",
					Name:        "Admit",
					NumIn:       1,
					NumOut:      1,
					ArgTypes:    []string{"string"},
					ReturnTypes: []string{"domain.FlowStepResult"},
					ArgNames:    []string{"key"},
					ReturnNames: []string{"r"},
				},
				"Release": {
					GoModule:    "github.com/kuetix/reqlimit",
					ModulePath:  "modules",
					FilePath:    "modules/reqlimit/transitions/limiter.go",
					Namespace:   "reqlimit",
					Class:       "limiter",
					Name:        "Release",
					NumIn:       1,
					NumOut:      1,
					ArgTypes:    []string{"string"},
					ReturnTypes: []string{"domain.FlowStepResult"},
					ArgNames:    []string{"releaseToken"},
					ReturnNames: []string{"r"},
				},
				"Snapshot": {
					GoModule:    "github.com/kuetix/reqlimit",
					ModulePath:  "modules",
					FilePath:    "modules/reqlimit/transitions/limiter.go",
					Namespace:   "reqlimit",
					Class:       "limiter",
					Name:        "Snapshot",
					NumIn:       0,
					NumOut:      1,
					ArgTypes:    []string{},
					ReturnTypes: []string{"domain.FlowStepResult"},
					ArgNames:    []string{},
					ReturnNames: []string{"r"},
				},
			},
		},
	})
}
