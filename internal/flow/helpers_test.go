package flow

import (
	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/providertest"
)

func init() { providertest.Register() }

var fakeConfig = config.VersionLine() + "providers: [fake]\n"
