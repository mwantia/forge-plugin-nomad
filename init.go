package nomad

import (
	"github.com/mwantia/forge-plugin-nomad/plugin/nomad"
	"github.com/mwantia/forge-sdk/pkg/plugins"
)

func init() {
	plugins.Register(nomad.PluginName, nomad.PluginDescription, nomad.NewNomadDriver)
}
