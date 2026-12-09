package main

import (
	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/modelquery"
)

var driverSet = bridge.DefaultDriverSet()

func modelRouter(capturer modelquery.ModelCapturer) modelquery.Router {
	router := modelquery.DefaultRouter(capturer, bridge.NewModelLister(driverSet, bridge.ModelQueryRunner))
	router.Default = modelquery.RecipeLister{Capturer: capturer, Parsers: bridge.PickerParsers(driverSet)}
	return router
}
