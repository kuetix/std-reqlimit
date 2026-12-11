package modules

import (
	di "github.com/kuetix/container"
	StdCoreModule "github.com/kuetix/std-core/modules"
)

func init() {
	di.Boot()
}

// Enable wires this package's reqlimit/limiter transitions (registered by
// this package's di.go init()), plus std-core's services/common - the
// example workflows under workflows/reqlimit/*.wsl use
// services/common/errors + response, the same convention
// github.com/kuetix/redis's own example workflows follow. The limiter
// transitions themselves need nothing from std-core; a host embedding
// Admit/Release/Snapshot in its own workflows (which already enable
// std-core for their own purposes) doesn't gain anything extra from this.
func Enable() {
	StdCoreModule.Enable()
}
