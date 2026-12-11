package modules

import (
	di "github.com/kuetix/container"
	"github.com/kuetix/engine/engine/defines"
	"github.com/kuetix/engine/engine/workflow"
	transitionsReqlimit "github.com/kuetix/reqlimit/modules/reqlimit/transitions"
)

func init() {
	di.Boot()
	di.DependencyInjection["reqlimit"] = func(name string) {
		di.ToResolve(defines.TransitionPrefix+"reqlimit"+"/"+"limiter", func() interface{} {
			return workflow.ServiceTransitionMapping{ServiceName: name, Name: "limiter", Impl: transitionsReqlimit.NewLimiterTransitions()}
		})
	}
}
