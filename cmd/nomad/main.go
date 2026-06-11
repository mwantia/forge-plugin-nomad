package main

import (
	"github.com/mwantia/forge-plugin-nomad/plugin/nomad"
	"github.com/mwantia/forge-sdk/pkg/plugins/grpc"
)

func main() {
	grpc.Serve(nomad.NewNomadDriver)
}
