package plugin

import (
	"github.com/mwantia/forge-plugin-nomad/internal/nomad"
	"github.com/mwantia/forge-sdk/pkg/plugins"
)

func init() {
	plugins.Register(nomad.PluginName, nomad.PluginDescription, nomad.NewNomadDriver)
}
